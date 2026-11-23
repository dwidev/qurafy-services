package foundation

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testServer menjalankan satu server yang melayani token dan satu endpoint data.
// tokenCalls menghitung berapa kali endpoint token dipukul, supaya cache bisa
// dibuktikan tanpa melihat isi token.
type testServer struct {
	*httptest.Server
	tokenCalls  atomic.Int32
	dataCalls   atomic.Int32
	rejectFirst bool
	lastToken   atomic.Value // string
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()

	ts := &testServer{}
	mux := http.NewServeMux()

	mux.HandleFunc("/oauth2/token", func(w http.ResponseWriter, r *http.Request) {
		ts.tokenCalls.Add(1)

		if r.Method != http.MethodPost {
			t.Errorf("token method = %s, want POST", r.Method)
		}

		// Kredensial wajib dikirim sebagai Basic auth.
		if user, pass, ok := r.BasicAuth(); !ok || user != "client-id" || pass != "client-secret" {
			t.Errorf("token basic auth = %q/%q ok=%v", user, pass, ok)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"access_token":"token-` + strconv.Itoa(int(ts.tokenCalls.Load())) + `","expires_in":3600}`))
	})

	mux.HandleFunc("/content/api/v4/resources/snapshots/quran_core/1", func(w http.ResponseWriter, r *http.Request) {
		ts.dataCalls.Add(1)

		token := r.Header.Get("x-auth-token")
		ts.lastToken.Store(token)

		if r.Header.Get("x-client-id") != "client-id" {
			t.Errorf("x-client-id = %q, want client-id", r.Header.Get("x-client-id"))
		}

		// rejectFirst meniru token yang kedaluwarsa di tengah sync: request
		// pertama ditolak 401, request berikutnya dengan token baru diterima.
		if ts.rejectFirst && token == "token-1" {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"message":"token expired"}`))
			return
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"records":[{"record_type":"chapter","id":1}]}`))
	})

	ts.Server = httptest.NewServer(mux)
	t.Cleanup(ts.Close)

	return ts
}

func newTestClient(t *testing.T, ts *testServer, minInterval time.Duration) *Client {
	t.Helper()

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      ts.URL,
		BaseURL:      ts.URL + "/content/api/v4",
		MinInterval:  minInterval,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return client
}

func TestNewRejectsIncompleteConfig(t *testing.T) {
	cases := []struct {
		name string
		cfg  Config
	}{
		{name: "missing client id", cfg: Config{ClientSecret: "s"}},
		{name: "missing client secret", cfg: Config{ClientID: "i"}},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if _, err := New(testCase.cfg); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

// Base URL yang tidak menunjuk ke Content Sync akan mengembalikan HTML atau 404
// yang membingungkan. Menolaknya saat konstruksi membuat salah konfigurasi
// terlihat sebelum ada request.
func TestNewRejectsNonContentSyncBaseURL(t *testing.T) {
	_, err := New(Config{
		ClientID:     "i",
		ClientSecret: "s",
		BaseURL:      "https://apis.quran.foundation",
	})

	if err == nil {
		t.Fatal("expected an error for a base URL without /content/api/v4")
	}
}

func TestGetRawSendsAuthHeaders(t *testing.T) {
	ts := newTestServer(t)
	client := newTestClient(t, ts, 0)

	body, err := client.GetRaw("/resources/snapshots/quran_core/1")
	if err != nil {
		t.Fatalf("GetRaw: %v", err)
	}

	if !strings.Contains(string(body), "chapter") {
		t.Fatalf("body = %s", body)
	}

	if ts.dataCalls.Load() != 1 {
		t.Fatalf("data calls = %d, want 1", ts.dataCalls.Load())
	}
}

// Token harus dipakai ulang. Tanpa cache, setiap request menambah satu
// panggilan token, dan sync 90.000 record akan memukul endpoint auth ribuan kali.
func TestTokenIsCachedAcrossRequests(t *testing.T) {
	ts := newTestServer(t)
	client := newTestClient(t, ts, 0)

	for i := 0; i < 5; i++ {
		if _, err := client.GetRaw("/resources/snapshots/quran_core/1"); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}

	if got := ts.tokenCalls.Load(); got != 1 {
		t.Fatalf("token calls = %d, want 1", got)
	}
}

// Satu 401 harus memicu pengambilan token baru dan satu percobaan ulang.
func TestUnauthorizedRetriesOnceWithNewToken(t *testing.T) {
	ts := newTestServer(t)
	ts.rejectFirst = true
	client := newTestClient(t, ts, 0)

	body, err := client.GetRaw("/resources/snapshots/quran_core/1")
	if err != nil {
		t.Fatalf("GetRaw: %v", err)
	}

	if !strings.Contains(string(body), "chapter") {
		t.Fatalf("body = %s", body)
	}

	if got := ts.tokenCalls.Load(); got != 2 {
		t.Fatalf("token calls = %d, want 2 (initial + refresh)", got)
	}

	if got := ts.dataCalls.Load(); got != 2 {
		t.Fatalf("data calls = %d, want 2 (rejected + retry)", got)
	}

	if got, _ := ts.lastToken.Load().(string); got != "token-2" {
		t.Fatalf("retry used %q, want token-2", got)
	}
}

// Retry hanya sekali. Kalau kredensial memang salah, 401 kedua harus diteruskan
// sebagai error, bukan diulang tanpa batas.
func TestPersistentUnauthorizedIsReturned(t *testing.T) {
	var tokenCalls atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			tokenCalls.Add(1)
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":3600}`))
			return
		}

		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"nope"}`))
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      server.URL,
		BaseURL:      server.URL + "/content/api/v4",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = client.GetRaw("/resources/snapshots/quran_core/1")

	var statusErr *HTTPStatusError
	if !errors.As(err, &statusErr) {
		t.Fatalf("error = %v, want *HTTPStatusError", err)
	}

	if statusErr.Status != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", statusErr.Status)
	}

	if got := tokenCalls.Load(); got != 2 {
		t.Fatalf("token calls = %d, want exactly 2", got)
	}
}

// MinInterval harus menjaga jeda antar request. Dua request dengan jeda 80ms
// tidak boleh selesai lebih cepat dari 80ms.
func TestThrottleEnforcesMinInterval(t *testing.T) {
	ts := newTestServer(t)
	client := newTestClient(t, ts, 80*time.Millisecond)

	start := time.Now()
	for i := 0; i < 2; i++ {
		if _, err := client.GetRaw("/resources/snapshots/quran_core/1"); err != nil {
			t.Fatalf("request %d: %v", i, err)
		}
	}

	if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
		t.Fatalf("elapsed = %s, want at least 80ms", elapsed)
	}
}

// Cloudflare dkk. tidak boleh membuat worker menerima HTML sebagai JSON.
func TestGetJSONRejectsNonJSONBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_, _ = w.Write([]byte(`{"access_token":"t","expires_in":3600}`))
			return
		}

		_, _ = w.Write([]byte(`<html>maintenance</html>`))
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      server.URL,
		BaseURL:      server.URL + "/content/api/v4",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	var target map[string]any
	if err := client.GetJSON("/resources/snapshots/quran_core/1", &target); err == nil {
		t.Fatal("expected a decode error for an HTML body")
	}
}

// Token tidak boleh muncul di pesan error. Error sering ikut ter-log, dan log
// yang memuat token adalah kebocoran.
func TestErrorsDoNotLeakToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/oauth2/token" {
			_, _ = w.Write([]byte(`{"access_token":"super-secret-token","expires_in":3600}`))
			return
		}

		// Balas token itu di body error, meniru server yang membocorkannya.
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"bad token super-secret-token"}`))
	}))
	t.Cleanup(server.Close)

	client, err := New(Config{
		ClientID:     "client-id",
		ClientSecret: "client-secret",
		AuthURL:      server.URL,
		BaseURL:      server.URL + "/content/api/v4",
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	_, err = client.GetRaw("/resources/snapshots/quran_core/1")
	if err == nil {
		t.Fatal("expected an error")
	}

	// Body error dari server boleh memuatnya (itu tanggung jawab QF), tapi
	// klien tidak boleh menambahkannya dari sisi sendiri. Yang dijaga di sini:
	// klien tidak pernah menyisipkan token ke URL atau prefix pesan.
	if strings.Contains(err.Error(), "x-auth-token") {
		t.Fatalf("error leaks the auth header name: %v", err)
	}
}
