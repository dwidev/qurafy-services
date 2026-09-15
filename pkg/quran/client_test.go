package quran

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestVersesByChapter_RequestsOneConfiguredPage(t *testing.T) {
	var requestedPage string
	var requestedPerPage string
	var requestedAudio string
	requestCount := 0

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Skipf("skipping test; network listen not permitted in environment: %v", err)
		return
	}

	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth2/token":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"token","expires_in":3600}`))
		case "/verses/by_chapter/2":
			requestCount++
			requestedPage = r.URL.Query().Get("page")
			requestedPerPage = r.URL.Query().Get("per_page")
			requestedAudio = r.URL.Query().Get("audio")
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"verses":[{"verse_key":"2:21"}],"pagination":{"current_page":2,"per_page":20,"total_pages":15}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	server.Listener = listener
	server.StartTLS()
	defer server.Close()

	client, err := NewClient(server.URL, server.URL, "client-id", "client-secret", server.Client())
	if err != nil {
		t.Fatalf("NewClient() error = %v", err)
	}

	payload, err := client.VersesByChapter(context.Background(), 2, 2, 20, 7)
	if err != nil {
		t.Fatalf("VersesByChapter() error = %v", err)
	}

	if len(payload) == 0 {
		t.Fatal("VersesByChapter() returned an empty payload")
	}

	if requestCount != 1 {
		t.Fatalf("verse request count = %d, want 1", requestCount)
	}

	if requestedPage != "2" || requestedPerPage != "20" || requestedAudio != "7" {
		t.Fatalf("pagination query = page=%q per_page=%q audio=%q, want page=2 per_page=20 audio=7", requestedPage, requestedPerPage, requestedAudio)
	}
}
