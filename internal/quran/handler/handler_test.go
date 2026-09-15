package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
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
