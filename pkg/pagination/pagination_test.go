package pagination_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/pkg/pagination"
)

func TestFromRequest(t *testing.T) {
	tests := []struct {
		name      string
		url       string
		wantPage  int
		wantLimit int
	}{
		{
			name:      "default values",
			url:       "/schedules",
			wantPage:  1,
			wantLimit: 10,
		},
		{
			name:      "custom valid values",
			url:       "/schedules?page=2&limit=20",
			wantPage:  2,
			wantLimit: 20,
		},
		{
			name:      "limit capped at max",
			url:       "/schedules?page=1&limit=100",
			wantPage:  1,
			wantLimit: pagination.MaxLimit,
		},
		{
			name:      "invalid negative values fallback to default",
			url:       "/schedules?page=-1&limit=0",
			wantPage:  1,
			wantLimit: 10,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			params := pagination.FromRequest(req)

			if params.Page != tc.wantPage {
				t.Errorf("expected page %d, got %d", tc.wantPage, params.Page)
			}

			if params.Limit != tc.wantLimit {
				t.Errorf("expected limit %d, got %d", tc.wantLimit, params.Limit)
			}
		})
	}
}

func TestOffset(t *testing.T) {
	p1 := pagination.Params{Page: 1, Limit: 10}
	if p1.Offset() != 0 {
		t.Errorf("expected offset 0 for page 1, got %d", p1.Offset())
	}

	p2 := pagination.Params{Page: 3, Limit: 10}
	if p2.Offset() != 20 {
		t.Errorf("expected offset 20 for page 3, got %d", p2.Offset())
	}
}

func TestNewMeta(t *testing.T) {
	params := pagination.Params{Page: 2, Limit: 10}
	meta := pagination.NewMeta(params, 35)

	if meta.Page != 2 {
		t.Errorf("expected page 2, got %d", meta.Page)
	}

	if meta.Limit != 10 {
		t.Errorf("expected limit 10, got %d", meta.Limit)
	}

	if meta.TotalItems != 35 {
		t.Errorf("expected totalItems 35, got %d", meta.TotalItems)
	}

	if meta.TotalPages != 4 {
		t.Errorf("expected totalPages 4, got %d", meta.TotalPages)
	}

	if !meta.HasNextPage {
		t.Errorf("expected hasNextPage true for page 2 of 4")
	}

	lastMeta := pagination.NewMeta(pagination.Params{Page: 4, Limit: 10}, 35)
	if lastMeta.HasNextPage {
		t.Errorf("expected hasNextPage false for page 4 of 4")
	}
}
