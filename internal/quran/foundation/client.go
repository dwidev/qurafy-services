// Package foundation berisi klien HTTP untuk Quran Foundation Content API.
//
// Paket ini hanya melakukan GET ke endpoint Content Sync. Tidak ada penulisan
// ke database. Token di-cache di memori dan tidak pernah dicetak ke log.
package foundation

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DefaultProduction berisi endpoint production QF.
const (
	DefaultAuthURL = "https://oauth2.quran.foundation"
	DefaultBaseURL = "https://apis.quran.foundation/content/api/v4"
)

// Config berisi kredensial dan endpoint. Semua field wajib untuk production.
type Config struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	BaseURL      string
}

// Client adalah klien QF dengan cache token di memori.
type Client struct {
	cfg  Config
	http *http.Client

	mu       sync.Mutex
	token    string
	expireAt time.Time
}

// New membuat klien baru. Endpoint kosong akan diisi default production.
func New(cfg Config) (*Client, error) {
	if cfg.ClientID == "" || cfg.ClientSecret == "" {
		return nil, fmt.Errorf("foundation: ClientID dan ClientSecret wajib diisi")
	}
	if cfg.AuthURL == "" {
		cfg.AuthURL = DefaultAuthURL
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = DefaultBaseURL
	}
	if !strings.HasSuffix(cfg.BaseURL, "/content/api/v4") {
		return nil, fmt.Errorf("foundation: BaseURL tidak menunjuk ke Content Sync (%s); harus berakhiran /content/api/v4", cfg.BaseURL)
	}
	return &Client{
		cfg:  cfg,
		http: &http.Client{Timeout: 60 * time.Second},
	}, nil
}

// BaseURL mengembalikan base URL yang dipakai.
func (c *Client) BaseURL() string { return c.cfg.BaseURL }

// HTTPStatusError terjadi saat QF membalas non-200.
type HTTPStatusError struct {
	Status int
	URL    string
	Body   string
}

func (e *HTTPStatusError) Error() string {
	body := e.Body
	if len(body) > 300 {
		body = body[:300] + "..."
	}
	return fmt.Sprintf("HTTP %d dari %s: %s", e.Status, e.URL, body)
}

// Token mengambil access token, memakai cache bila masih berlaku.
func (c *Client) Token() (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.token != "" && time.Now().Before(c.expireAt) {
		return c.token, nil
	}

	form := url.Values{"grant_type": {"client_credentials"}, "scope": {"content"}}
	req, err := http.NewRequest(http.MethodPost, c.cfg.AuthURL+"/oauth2/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("foundation: minta token: %w", err)
	}
	defer res.Body.Close()

	body, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return "", &HTTPStatusError{Status: res.StatusCode, URL: req.URL.String(), Body: string(body)}
	}

	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return "", fmt.Errorf("foundation: decode token: %w", err)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("foundation: response token tanpa access_token")
	}

	c.token = payload.AccessToken
	// Kurangi 60 detik supaya tidak memakai token yang hampir kedaluwarsa.
	ttl := time.Duration(payload.ExpiresIn) * time.Second
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	c.expireAt = time.Now().Add(ttl - time.Minute)
	return c.token, nil
}

// GetRaw melakukan GET dan mengembalikan body mentah. URL boleh relatif
// terhadap BaseURL (mis. "/resources/snapshots/quran_core/1").
func (c *Client) GetRaw(path string) ([]byte, error) {
	token, err := c.Token()
	if err != nil {
		return nil, err
	}

	full := path
	if !strings.HasPrefix(path, "http") {
		full = c.cfg.BaseURL + "/" + strings.TrimPrefix(path, "/")
	}

	req, err := http.NewRequest(http.MethodGet, full, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("x-auth-token", token)
	req.Header.Set("x-client-id", c.cfg.ClientID)
	req.Header.Set("Accept", "application/json")

	res, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("foundation: GET %s: %w", full, err)
	}
	defer res.Body.Close()

	body, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, fmt.Errorf("foundation: baca body %s: %w", full, err)
	}
	if res.StatusCode != http.StatusOK {
		return body, &HTTPStatusError{Status: res.StatusCode, URL: full, Body: string(body)}
	}
	return body, nil
}

// GetJSON melakukan GET lalu decode ke target.
func (c *Client) GetJSON(path string, target any) error {
	body, err := c.GetRaw(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, target)
}
