// Package foundation berisi klien HTTP untuk Quran Foundation Content API.
//
// Paket ini hanya melakukan GET ke endpoint Content Sync. Tidak ada penulisan
// ke database. Token di-cache di memori dan tidak pernah dicetak ke log.
package foundation

import (
	"encoding/json"
	"errors"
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

	// MinInterval memberi jeda minimum antar request ke QF. Nol berarti tanpa
	// jeda. Worker sync memakai ini supaya tidak diblokir rate limit saat
	// menarik puluhan ribu record.
	MinInterval time.Duration
}

// Client adalah klien QF dengan cache token di memori.
type Client struct {
	cfg  Config
	http *http.Client

	mu       sync.Mutex
	token    string
	expireAt time.Time

	// throttle menjaga jeda minimum antar request. Dipisah dari mu supaya
	// menunggu jeda tidak menahan pemegang token.
	throttleMu sync.Mutex
	lastCall   time.Time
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
//
// Token QF bisa kedaluwarsa di tengah sync panjang walaupun cache kita belum
// melewati expireAt — jam server, rotasi key, atau token yang dicabut. Satu
// retry saat 401 dengan token baru menghindari kegagalan yang tidak perlu,
// tanpa menyembunyikan kredensial yang memang salah: percobaan kedua memakai
// token yang baru diambil, dan 401 kedua diteruskan sebagai error.
func (c *Client) GetRaw(path string) ([]byte, error) {
	full := path
	if !strings.HasPrefix(path, "http") {
		full = c.cfg.BaseURL + "/" + strings.TrimPrefix(path, "/")
	}

	body, err := c.doGet(full)
	var statusErr *HTTPStatusError
	if errors.As(err, &statusErr) && statusErr.Status == http.StatusUnauthorized {
		c.invalidateToken()
		body, err = c.doGet(full)
	}

	return body, err
}

// doGet menjalankan satu request GET lengkap dengan throttle.
func (c *Client) doGet(full string) ([]byte, error) {
	c.throttle()

	token, err := c.Token()
	if err != nil {
		return nil, err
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

// invalidateToken memaksa Token() mengambil token baru pada panggilan berikutnya.
func (c *Client) invalidateToken() {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.token = ""
	c.expireAt = time.Time{}
}

// throttle menahan request sampai jeda minimum sejak request sebelumnya lewat.
func (c *Client) throttle() {
	if c.cfg.MinInterval <= 0 {
		return
	}

	c.throttleMu.Lock()
	defer c.throttleMu.Unlock()

	if !c.lastCall.IsZero() {
		if wait := c.cfg.MinInterval - time.Since(c.lastCall); wait > 0 {
			time.Sleep(wait)
		}
	}

	c.lastCall = time.Now()
}

// GetJSON melakukan GET lalu decode ke target.
func (c *Client) GetJSON(path string, target any) error {
	body, err := c.GetRaw(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(body, target)
}
