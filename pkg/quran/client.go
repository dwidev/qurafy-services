package quran

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRecitationID = 7
	DefaultVerseParams  = "?words=true&word_fields=text_uthmani,text_qpc_hafs&fields=text_uthmani,chapter_id,verse_number,juz_number,page_number&translations=33,57"
)

type Client interface {
	Chapters(context.Context) (json.RawMessage, error)
	VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error)
	VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error)
	VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error)
	Recitations(ctx context.Context, language string) (json.RawMessage, error)
	ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error)
	AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error)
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
		return nil, fmt.Errorf("QURAN_API_BASE_URL must be not null")
	}

	authURL = strings.TrimRight(strings.TrimSpace(authURL), "/")
	if authURL == "" {
		return nil, fmt.Errorf("QURAN_API_AUTH_URLs must be not null")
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

func (c *HTTPClient) VersesByChapter(ctx context.Context, chapter, page, perPage, audioRecitationID int) (json.RawMessage, error) {
	return c.fetchPage(ctx, "/verses/by_chapter/"+strconv.Itoa(chapter), page, perPage, audioRecitationID)
}

func (c *HTTPClient) VersesByJuz(ctx context.Context, juz, audioRecitationID int) (json.RawMessage, error) {
	return c.fetchAllPages(ctx, "/verses/by_juz/"+strconv.Itoa(juz), audioRecitationID)
}

func (c *HTTPClient) VersesByRange(ctx context.Context, fromKey, toKey string, audioRecitationID int) (json.RawMessage, error) {
	path := fmt.Sprintf("/verses/by_range?from=%s&to=%s", fromKey, toKey)
	return c.fetchAllPages(ctx, path, audioRecitationID)
}

func (c *HTTPClient) Recitations(ctx context.Context, language string) (json.RawMessage, error) {
	path := "/resources/recitations"
	if strings.TrimSpace(language) != "" {
		path += "?language=" + url.QueryEscape(language)
	}
	return c.get(ctx, path)
}

func (c *HTTPClient) ChapterRecitation(ctx context.Context, recitationID, chapter int) (json.RawMessage, error) {
	path := fmt.Sprintf("/chapter_recitations/%d/%d", recitationID, chapter)
	return c.get(ctx, path)
}

func (c *HTTPClient) AyahRecitation(ctx context.Context, recitationID int, verseKey string) (json.RawMessage, error) {
	path := fmt.Sprintf("/recitations/%d/by_ayah/%s", recitationID, verseKey)
	return c.get(ctx, path)
}

func verseParams(audioRecitationID int) string {
	if audioRecitationID <= 0 {
		audioRecitationID = DefaultRecitationID
	}
	return fmt.Sprintf("%s&audio=%d", DefaultVerseParams, audioRecitationID)
}

func (c *HTTPClient) fetchPage(ctx context.Context, basePath string, page, perPage, audioRecitationID int) (json.RawMessage, error) {
	sep := "&"
	if !strings.Contains(basePath, "?") {
		sep = "?"
		basePath += sep + strings.TrimPrefix(verseParams(audioRecitationID), "?")
	} else {
		basePath += sep + strings.TrimPrefix(verseParams(audioRecitationID), "?")
	}
	path := fmt.Sprintf("%s&per_page=%d&page=%d", basePath, perPage, page)
	return c.get(ctx, path)
}

func (c *HTTPClient) fetchAllPages(ctx context.Context, basePath string, audioRecitationID int) (json.RawMessage, error) {
	type paginationEnvelope struct {
		Verses     []json.RawMessage `json:"verses"`
		Pagination struct {
			PerPage      int  `json:"per_page"`
			CurrentPage  int  `json:"current_page"`
			NextPage     *int `json:"next_page"`
			TotalPages   int  `json:"total_pages"`
			TotalRecords int  `json:"total_records"`
		} `json:"pagination"`
	}

	params := verseParams(audioRecitationID)
	sep := "&"
	prefix := basePath
	if !strings.Contains(prefix, "?") {
		prefix += params
	} else {
		prefix += sep + strings.TrimPrefix(params, "?")
	}

	firstRequestPath := fmt.Sprintf("%s&per_page=50&page=1", prefix)
	firstRequestPayload, err := c.get(ctx, firstRequestPath)
	if err != nil {
		return nil, err
	}

	var firstResponse paginationEnvelope
	if err := json.Unmarshal(firstRequestPayload, &firstResponse); err != nil {
		return firstRequestPayload, nil
	}

	totalPages := firstResponse.Pagination.TotalPages

	if totalPages <= 1 {
		wrapped, err := json.Marshal(map[string]any{
			"verses":        firstResponse.Verses,
			"total_records": len(firstResponse.Verses),
		})
		if err != nil {
			return nil, fmt.Errorf("marshal all verses: %w", err)
		}
		return json.RawMessage(wrapped), nil
	}

	remainingCount := totalPages - 1
	pageChunks := make([][]json.RawMessage, remainingCount)

	var wg sync.WaitGroup
	errChan := make(chan error, remainingCount)
	sem := make(chan struct{}, 10)

	for i := range remainingCount {
		pageNum := i + 2
		chunkIdx := i

		wg.Add(1)
		go func(p, idx int) {
			defer wg.Done()

			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				errChan <- ctx.Err()
				return
			}

			pagePath := fmt.Sprintf("%s&per_page=50&page=%d", prefix, p)
			pBytes, err := c.get(ctx, pagePath)
			if err != nil {
				errChan <- fmt.Errorf("fetch page %d: %w", p, err)
				return
			}

			var pResp paginationEnvelope
			if err := json.Unmarshal(pBytes, &pResp); err != nil {
				errChan <- fmt.Errorf("unmarshal page %d: %w", p, err)
				return
			}

			pageChunks[idx] = pResp.Verses
		}(pageNum, chunkIdx)
	}

	wg.Wait()
	close(errChan)

	var firstErr error
	for err := range errChan {
		if firstErr == nil && err != nil && !errors.Is(err, context.Canceled) {
			firstErr = err
		}
	}
	if firstErr != nil {
		return nil, firstErr
	}

	allVerses := make([]json.RawMessage, 0, firstResponse.Pagination.TotalRecords)
	allVerses = append(allVerses, firstResponse.Verses...)
	for _, chunk := range pageChunks {
		allVerses = append(allVerses, chunk...)
	}

	wrapped, err := json.Marshal(map[string]any{
		"verses":        allVerses,
		"total_records": len(allVerses),
	})
	if err != nil {
		return nil, fmt.Errorf("marshal all verses: %w", err)
	}

	return json.RawMessage(wrapped), nil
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
