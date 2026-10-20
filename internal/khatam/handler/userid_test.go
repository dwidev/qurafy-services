package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	appmiddleware "qurafy-services/internal/middleware"
)

// withUserID menempelkan principal dengan id tertentu, meniru JWTAuth.
func withUserID(r *http.Request, userID string) *http.Request {
	return r.WithContext(appmiddleware.WithPrincipal(r.Context(), appmiddleware.Principal{UserID: userID}))
}

// TestHandlerUserID_BlankIsUnauthorized memastikan principal kosong maupun yang
// hanya berisi spasi tidak pernah lolos sebagai pemanggil sah (401).
func TestHandlerUserID_BlankIsUnauthorized(t *testing.T) {
	handler := New(nil)

	for _, raw := range []string{"", "   ", "\t", "\n "} {
		t.Run("raw="+raw, func(t *testing.T) {
			request := withUserID(httptest.NewRequest(http.MethodGet, "/", nil), raw)
			response := httptest.NewRecorder()

			got, ok := handler.userID(response, request)

			if ok {
				t.Fatalf("id %q harus ditolak, tetapi lolos sebagai %q", raw, got)
			}
			if response.Code != http.StatusUnauthorized {
				t.Fatalf("id %q: code = %d, mau 401", raw, response.Code)
			}
		})
	}
}

// TestHandlerUserID_TrimsSurroundingSpace menutup bagian penting dari langkah
// ini: helper mengembalikan id yang sudah di-trim, bukan nilai mentah. Sebelum
// disatukan, sebagian handler mengembalikan nilai ber-spasi dan sebagian tidak,
// sehingga pemanggil yang sama bisa diteruskan ke usecase dengan dua bentuk
// berbeda.
func TestHandlerUserID_TrimsSurroundingSpace(t *testing.T) {
	handler := New(nil)

	request := withUserID(httptest.NewRequest(http.MethodGet, "/", nil), "  user-1  ")
	response := httptest.NewRecorder()

	got, ok := handler.userID(response, request)

	if !ok {
		t.Fatalf("id sah harus diterima, code = %d", response.Code)
	}
	if got != "user-1" {
		t.Fatalf("id = %q, mau %q (harus di-trim)", got, "user-1")
	}
}

// TestHandlerUserID_ValidIDPassesThrough memastikan id normal apa adanya.
func TestHandlerUserID_ValidIDPassesThrough(t *testing.T) {
	handler := New(nil)

	request := withUserID(httptest.NewRequest(http.MethodGet, "/", nil), "user-1")
	response := httptest.NewRecorder()

	got, ok := handler.userID(response, request)

	if !ok || got != "user-1" {
		t.Fatalf("id = %q, ok = %v, mau \"user-1\", true", got, ok)
	}
	if response.Code != http.StatusOK {
		t.Fatalf("id sah tidak boleh menulis status, code = %d", response.Code)
	}
}
