package handler

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	appmiddleware "qurafy-services/internal/middleware"
)

// withUser menempelkan principal ke request, meniru JWTAuth.
func withUser(r *http.Request, userID string) *http.Request {
	return r.WithContext(appmiddleware.WithPrincipal(r.Context(), appmiddleware.Principal{UserID: userID}))
}

// TestHandlersRequireAuthenticatedUser memastikan seluruh endpoint grup menolak
// pemanggil tanpa sesi (401), sesuai §6 "Semua endpoint butuh Auth".
func TestHandlersRequireAuthenticatedUser(t *testing.T) {
	handler := New(nil)

	tests := []struct {
		name   string
		method string
		h      http.HandlerFunc
	}{
		{name: "me", method: http.MethodGet, h: handler.Me},
		{name: "detail", method: http.MethodGet, h: handler.Detail},
		{name: "relay-slots", method: http.MethodGet, h: handler.RelaySlots},
		{name: "analytics", method: http.MethodGet, h: handler.Analytics},
		{name: "history", method: http.MethodGet, h: handler.History},
		{name: "history-detail", method: http.MethodGet, h: handler.HistoryDetail},
		{name: "user-search", method: http.MethodGet, h: handler.UserSearch},
		{name: "invitations", method: http.MethodGet, h: handler.Invitations},
		{name: "create", method: http.MethodPost, h: handler.Create},
		{name: "start", method: http.MethodPost, h: handler.Start},
		{name: "take", method: http.MethodPost, h: handler.TakeSlot},
		{name: "relay-regenerate", method: http.MethodPost, h: handler.RegenerateRelay},
		{name: "update", method: http.MethodPatch, h: handler.UpdateSettings},
		{name: "privacy", method: http.MethodPut, h: handler.UpdatePrivacy},
		{name: "leave", method: http.MethodDelete, h: handler.Leave},
		{name: "delete", method: http.MethodDelete, h: handler.Delete},
		{name: "restore", method: http.MethodPost, h: handler.Restore},
		{name: "invite", method: http.MethodGet, h: handler.InviteInfo},
		{name: "invite-close", method: http.MethodPost, h: handler.CloseInvite},
		{name: "invite-reopen", method: http.MethodPost, h: handler.ReopenInvite},
		{name: "invitation-accept", method: http.MethodPost, h: handler.AcceptInvitation},
		{name: "invitation-reject", method: http.MethodPost, h: handler.RejectInvitation},
		{name: "join", method: http.MethodPost, h: handler.Join},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(test.method, "/", strings.NewReader("{}"))
			response := httptest.NewRecorder()

			test.h(response, request)

			if response.Code != http.StatusUnauthorized {
				t.Fatalf("tanpa auth: code = %d, mau 401", response.Code)
			}
		})
	}
}

// TestCreateRejectsMalformedJSON memastikan body rusak ditolak 400 sebelum
// usecase disentuh.
func TestCreateRejectsMalformedJSON(t *testing.T) {
	handler := New(nil)

	request := withUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{not json")), "u-1")
	response := httptest.NewRecorder()

	handler.Create(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("body rusak: code = %d, mau 400", response.Code)
	}
}

// TestCreateRejectsBadTargetDate memastikan tanggal target yang bukan
// YYYY-MM-DD ditolak 400 sebelum service.
func TestCreateRejectsBadTargetDate(t *testing.T) {
	handler := New(nil)

	body := `{"name":"Grup","mode":"estafet","targetDate":"06-10-2026"}`
	request := withUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), "u-1")
	response := httptest.NewRecorder()

	handler.Create(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("targetDate salah: code = %d, mau 400", response.Code)
	}
}

// TestCreateRejectsBadStartDate memastikan startDate yang bukan YYYY-MM-DD
// ditolak 400 sebelum service disentuh.
func TestCreateRejectsBadStartDate(t *testing.T) {
	handler := New(nil)

	body := `{"name":"Grup","targetDate":"2026-10-06","startDate":"20-09-2026"}`
	request := withUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), "u-1")
	response := httptest.NewRecorder()

	handler.Create(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("startDate salah: code = %d, mau 400", response.Code)
	}
}

// TestStartAcceptsEmptyAndForceBody memastikan POST /start menerima body kosong
// (start biasa) maupun {"force":true} TANPA menolaknya sebagai JSON rusak (400).
// Body kosong dulu bisa memicu 400 karena io.EOF dari decoder.
func TestStartAcceptsEmptyAndForceBody(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{"body kosong", ""},
		{"body force", `{"force":true}`},
		{"body startNow", `{"startNow":true}`},
		{"body startNow+force", `{"startNow":true,"force":true}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			handler := New(nil) // service nil → jalur decode tetap harus lolos
			request := withUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body)), "u-1")
			response := httptest.NewRecorder()

			// Panic karena service nil membuktikan decode LOLOS (bukan 400).
			func() {
				defer func() { _ = recover() }()
				handler.Start(response, request)
			}()

			if response.Code == http.StatusBadRequest {
				t.Fatalf("%s: tidak boleh 400 (JSON valid/EOF), dapat %d", tc.name, response.Code)
			}
		})
	}
}

// TestStartRejectsMalformedJSON memastikan body rusak tetap ditolak 400.
func TestStartRejectsMalformedJSON(t *testing.T) {
	handler := New(nil)

	request := withUser(httptest.NewRequest(http.MethodPost, "/", strings.NewReader("{not json")), "u-1")
	response := httptest.NewRecorder()

	handler.Start(response, request)

	if response.Code != http.StatusBadRequest {
		t.Fatalf("body rusak: code = %d, mau 400", response.Code)
	}
}

// TestUserSearchEmptyQueryReturnsEmpty memastikan kueri kosong mengembalikan []
// tanpa menyentuh repository (§6.13).
func TestUserSearchEmptyQueryReturnsEmpty(t *testing.T) {
	handler := New(nil)

	request := withUser(httptest.NewRequest(http.MethodGet, "/?q=", nil), "u-1")
	response := httptest.NewRecorder()

	handler.UserSearch(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("kueri kosong: code = %d, mau 200", response.Code)
	}
	if !strings.Contains(response.Body.String(), `"data":[]`) {
		t.Fatalf("kueri kosong: body = %s, mau data []", response.Body.String())
	}
}

// TestResolveStartedAt_BlankDefaultsToNowAndLogs menutup kontrak transisi:
// startedAt kosong masih diterima (perilaku klien tidak berubah -> bukan 400),
// tetapi dicatat Warn sebagai bukti klien belum mengirim timestamp. startedAt
// menentukan activityDate sesi, jadi tanpa catatan ini sesi bisa tercatat di
// hari yang salah tanpa jejak.
func TestResolveStartedAt_BlankDefaultsToNowAndLogs(t *testing.T) {
	var logBuf bytes.Buffer
	handler := New(nil).WithLogger(slog.New(slog.NewTextHandler(&logBuf, nil)))

	request := httptest.NewRequest(http.MethodPost, "/api/v1/khatam/groups/grp-1/sessions", nil)

	got, err := handler.resolveStartedAt(request, "")
	if err != nil {
		t.Fatalf("kosong harus diterima (bukan error), dapat: %v", err)
	}
	if got.IsZero() {
		t.Fatal("kosong harus jatuh ke waktu sekarang, dapat zero time")
	}

	if logged := logBuf.String(); !strings.Contains(logged, "missing startedAt") {
		t.Errorf("kekosongan startedAt harus tercatat, log = %q", logged)
	}
}

// TestResolveStartedAt_ValueIsUsedWithoutLogging: bila klien mengirim timestamp,
// nilai itu yang dipakai dan tidak ada peringatan.
func TestResolveStartedAt_ValueIsUsedWithoutLogging(t *testing.T) {
	var logBuf bytes.Buffer
	handler := New(nil).WithLogger(slog.New(slog.NewTextHandler(&logBuf, nil)))

	request := httptest.NewRequest(http.MethodPost, "/api/v1/khatam/groups/grp-1/sessions", nil)

	got, err := handler.resolveStartedAt(request, "2026-09-12T08:00:00Z")
	if err != nil {
		t.Fatalf("timestamp valid tidak boleh error: %v", err)
	}
	if got.UTC().Format(time.RFC3339) != "2026-09-12T08:00:00Z" {
		t.Fatalf("nilai klien harus dipakai apa adanya, dapat %s", got.UTC().Format(time.RFC3339))
	}

	if logged := logBuf.String(); logged != "" {
		t.Errorf("timestamp valid tidak boleh memicu log, log = %q", logged)
	}
}

// TestResolveStartedAt_MalformedRejected: nilai yang ADA tapi bentuknya salah
// tetap 400 INVALID_REQUEST, sama seperti khatam.
func TestResolveStartedAt_MalformedRejected(t *testing.T) {
	handler := New(nil)

	request := httptest.NewRequest(http.MethodPost, "/api/v1/khatam/groups/grp-1/sessions", nil)

	if _, err := handler.resolveStartedAt(request, "20-09-2026"); err == nil {
		t.Fatal("timestamp salah bentuk harus ditolak")
	}
}

// klien tidak mengirim `limit`, dan menghormati `limit` klien bila dikirim
// (§3.20.4).
func TestRelaySlotsDefaultLimit(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want int
	}{
		{name: "default", url: "/", want: relaySlotsDefaultLimit},
		{name: "explicit", url: "/?limit=7", want: 7},
		{name: "explicit-max", url: "/?limit=5", want: 5},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.url, nil)

			params := relaySlotsParams(request)

			if params.Limit != test.want {
				t.Fatalf("limit = %d, mau %d", params.Limit, test.want)
			}
		})
	}
}

// TestRelaySlotsRejectsInvalidFilters memastikan param `mine`, `sort`, dan
// `date` divalidasi SEBELUM service disentuh (400, bukan panic di service nil).
func TestRelaySlotsRejectsInvalidFilters(t *testing.T) {
	handler := New(nil)

	tests := []struct {
		name string
		url  string
	}{
		{name: "mine-bogus", url: "/?mine=yes"},
		{name: "sort-bogus", url: "/?sort=random"},
		{name: "date-bogus", url: "/?date=12-09-2026"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			// Validasi filter terjadi SEBELUM chi.URLParam & service dipanggil,
			// jadi request tanpa route param pun cukup memicu 400.
			request := withUser(httptest.NewRequest(http.MethodGet, test.url, nil), "u-1")
			response := httptest.NewRecorder()

			handler.RelaySlots(response, request)

			if response.Code != http.StatusBadRequest {
				t.Fatalf("filter tak sah: code = %d, mau 400", response.Code)
			}
		})
	}
}
