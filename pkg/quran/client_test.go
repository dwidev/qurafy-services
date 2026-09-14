package quran

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersesByChapter_RequestsOneConfiguredPage(t *testing.T) {
	var requestedPage string
	var requestedPerPage string
	requestCount := 0

	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token","expires_in":3600}`))
		case "/verses/by_chapter/2":
			requestCount++
			requestedPage = r.URL.Query().Get("page")
			requestedPerPage = r.URL.Query().Get("per_page")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"verses":[{"verse_key":"2:21"}],"pagination":{"current_page":2,"per_page":20,"total_pages":15}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client, err := NewClient(server.URL, server.URL, "client-id", "client-secret", server.Client())
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	payload, err := client.VersesByChapter(context.Background(), 2, 2, 20)
	if err != nil {
		t.Fatalf("VersesByChapter() error = %v", err)
	}

	if len(payload) == 0 {
		t.Fatal("VersesByChapter() returned an empty payload")
	}

	if requestCount != 1 {
		t.Fatalf("verse request count = %d, want 1", requestCount)
	}

	if requestedPage != "2" || requestedPerPage != "20" {
		t.Fatalf("pagination query = page=%q per_page=%q, want page=2 per_page=20", requestedPage, requestedPerPage)
	}
}
