package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestVersePaginationParams(t *testing.T) {
	tests := []struct {
		name        string
		url         string
		wantPage    int
		wantPerPage int
		wantOK      bool
	}{
		{
			name:        "uses documented defaults",
			url:         "/api/v1/quran/chapters/2/verses",
			wantPage:    1,
			wantPerPage: 20,
			wantOK:      true,
		},
		{
			name:        "accepts valid values",
			url:         "/api/v1/quran/chapters/2/verses?page=3&per_page=50",
			wantPage:    3,
			wantPerPage: 50,
			wantOK:      true,
		},
		{
			name:   "rejects invalid page",
			url:    "/api/v1/quran/chapters/2/verses?page=0",
			wantOK: false,
		},
		{
			name:   "rejects per page above maximum",
			url:    "/api/v1/quran/chapters/2/verses?per_page=51",
			wantOK: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.url, nil)
			page, perPage, ok := versePaginationParams(request)

			if ok != test.wantOK {
				t.Fatalf("versePaginationParams() ok = %t, want %t", ok, test.wantOK)
			}

			if !ok {
				return
			}

			if page != test.wantPage || perPage != test.wantPerPage {
				t.Fatalf("versePaginationParams() = (%d, %d), want (%d, %d)", page, perPage, test.wantPage, test.wantPerPage)
			}
		})
	}
}

func TestAudioParam(t *testing.T) {
	tests := []struct {
		name string
		url  string
		want int
	}{
		{
			name: "defaults to 7",
			url:  "/api/v1/quran/chapters/2/verses",
			want: 7,
		},
		{
			name: "parses custom audio param",
			url:  "/api/v1/quran/chapters/2/verses?audio=2",
			want: 2,
		},
		{
			name: "falls back to default on invalid param",
			url:  "/api/v1/quran/chapters/2/verses?audio=-1",
			want: 7,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.url, nil)
			got := audioParam(request)
			if got != test.want {
				t.Errorf("audioParam() = %d, want %d", got, test.want)
			}
		})
	}
}

func TestOptionalBoolParam(t *testing.T) {
	tests := []struct {
		name    string
		url     string
		wantNil bool
		wantVal bool
		wantOk  bool
	}{
		{name: "absent is no filter", url: "/api/v1/quran/recitations", wantNil: true, wantOk: true},
		{name: "true", url: "/api/v1/quran/recitations?hasAyahAudio=true", wantVal: true, wantOk: true},
		{name: "false", url: "/api/v1/quran/recitations?hasAyahAudio=false", wantVal: false, wantOk: true},
		{name: "invalid", url: "/api/v1/quran/recitations?hasAyahAudio=maybe", wantOk: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, test.url, nil)
			got, ok := optionalBoolParam(request, "hasAyahAudio")

			if ok != test.wantOk {
				t.Fatalf("optionalBoolParam() ok = %t, want %t", ok, test.wantOk)
			}
			if !ok {
				return
			}
			if test.wantNil {
				if got != nil {
					t.Fatalf("optionalBoolParam() = %v, want nil", *got)
				}
				return
			}
			if got == nil || *got != test.wantVal {
				t.Fatalf("optionalBoolParam() = %v, want %t", got, test.wantVal)
			}
		})
	}
}

func TestRecitations_RejectsInvalidBool(t *testing.T) {
	// Handler menolak sebelum menyentuh usecase, jadi service nil tetap aman.
	h := &Handler{}

	request := httptest.NewRequest(http.MethodGet, "/api/v1/quran/recitations?hasAyahAudio=maybe", nil)
	recorder := httptest.NewRecorder()
	h.Recitations(recorder, request)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, mau 400", recorder.Code)
	}
}

func TestMushafPage_RejectsInvalidPathVariable(t *testing.T) {
	// Handler menolak sebelum menyentuh usecase, jadi service nil tetap aman.
	h := &Handler{}

	for _, page := range []string{"0", "abc", "-1"} {
		t.Run(page, func(t *testing.T) {
			routeCtx := chi.NewRouteContext()
			routeCtx.URLParams.Add("page", page)

			request := httptest.NewRequest(http.MethodGet, "/api/v1/quran/pages/"+page, nil)
			request = request.WithContext(context.WithValue(request.Context(), chi.RouteCtxKey, routeCtx))

			recorder := httptest.NewRecorder()
			h.MushafPage(recorder, request)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, mau 400", recorder.Code)
			}
		})
	}
}
