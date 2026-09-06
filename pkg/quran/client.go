package quran

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL = "https://apis.quran.foundation/content/api/v4"
	DefaultAuthURL = "https://oauth2.quran.foundation"
)

type Client interface {
	Chapters(context.Context) (json.RawMessage, error)
	VersesByChapter(context.Context, int) (json.RawMessage, error)
	VersesByJuz(context.Context, int) (json.RawMessage, error)
	VersesByPage(context.Context, int) (json.RawMessage, error)
}

type HTTPClient struct {
	baseURL      string
	authURL      string
	clientID     string
	clientSecret string
	httpClient   *http.Client
	tokenMu      sync.Mutex
	accessToken  string
	tokenExpiry  time.Time
}

func NewClient(baseURL, authURL, clientID, clientSecret string, httpClient *http.Client) (*HTTPClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	authURL = strings.TrimRight(strings.TrimSpace(authURL), "/")
	if authURL == "" {
		authURL = DefaultAuthURL
	}
	parsed, err := url.Parse(baseURL)
	authParsed, authErr := url.Parse(authURL)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || authErr != nil || authParsed.Scheme != "https" || authParsed.Host == "" {
		return nil, fmt.Errorf("quran API base URL must be a valid HTTPS URL")
	}
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" {
		return nil, fmt.Errorf("QURAN_CLIENT_ID and QURAN_CLIENT_SECRET are required")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &HTTPClient{baseURL: baseURL, authURL: authURL, clientID: clientID, clientSecret: clientSecret, httpClient: httpClient}, nil
}

func (c *HTTPClient) Chapters(ctx context.Context) (json.RawMessage, error) {
	return c.get(ctx, "/chapters")
}

func (c *HTTPClient) VersesByChapter(ctx context.Context, chapter int) (json.RawMessage, error) {
	return c.get(ctx, "/verses/by_chapter/"+strconv.Itoa(chapter))
}

func (c *HTTPClient) VersesByJuz(ctx context.Context, juz int) (json.RawMessage, error) {
	return c.get(ctx, "/verses/by_juz/"+strconv.Itoa(juz))
}

func (c *HTTPClient) VersesByPage(ctx context.Context, page int) (json.RawMessage, error) {
	return c.get(ctx, "/verses/by_page/"+strconv.Itoa(page))
}

func (c *HTTPClient) get(ctx context.Context, path string) (json.RawMessage, error) {
	return c.do(ctx, path, true)
}

func (c *HTTPClient) do(ctx context.Context, path string, retry bool) (json.RawMessage, error) {
	token, err := c.token(ctx)
	if err != nil {
		return nil, err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("create Quran API request: %w", err)
	}

	request.Header.Set("Accept", "application/json")
	request.Header.Set("x-auth-token", token)
	request.Header.Set("x-client-id", c.clientID)
	response, err := c.httpClient.Do(request)

	if err != nil {
		return nil, fmt.Errorf("call Quran API: %w", err)
	}
	defer response.Body.Close()

	if response.StatusCode == http.StatusUnauthorized && retry {
		c.invalidateToken()
		return c.do(ctx, path, false)
	}

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return nil, fmt.Errorf("Quran API returned status %d", response.StatusCode)
	}

	var payload json.RawMessage
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return nil, fmt.Errorf("decode Quran API response: %w", err)
	}

	return payload, nil
}

func (c *HTTPClient) token(ctx context.Context) (string, error) {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	if c.accessToken != "" && time.Now().Before(c.tokenExpiry) {
		return c.accessToken, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.authURL+"/oauth2/token", strings.NewReader("grant_type=client_credentials&scope=content"))
	if err != nil {
		return "", fmt.Errorf("create Quran API token request: %w", err)
	}
	request.SetBasicAuth(c.clientID, c.clientSecret)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("request Quran API token: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return "", fmt.Errorf("Quran API token endpoint returned status %d", response.StatusCode)
	}
	var payload struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		return "", fmt.Errorf("decode Quran API token response: %w", err)
	}
	if payload.AccessToken == "" {
		return "", fmt.Errorf("Quran API token response has no access token")
	}
	c.accessToken = payload.AccessToken
	lifetime := time.Duration(payload.ExpiresIn) * time.Second
	if lifetime <= 0 {
		lifetime = time.Hour
	}
	if lifetime > time.Minute {
		lifetime -= time.Minute
	}
	c.tokenExpiry = time.Now().Add(lifetime)
	return c.accessToken, nil
}

func (c *HTTPClient) invalidateToken() {
	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()
	c.accessToken = ""
	c.tokenExpiry = time.Time{}
}
