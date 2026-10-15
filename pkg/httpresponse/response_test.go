package httpresponse

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"qurafy-services/pkg/pagination"
)

type summaryStub struct {
	TotalSlots int `json:"totalSlots"`
	DoneSlots  int `json:"doneSlots"`
}

// decodeBody men-decode body respons menjadi map agar key bisa diperiksa.
func decodeBody(t *testing.T, body []byte) map[string]any {
	t.Helper()

	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode: %v", err)
	}

	return out
}

// TestPaginatedWithSummary_IncludesSummary memastikan summary muncul sebagai key
// sibling di samping data & pagination.
func TestPaginatedWithSummary_IncludesSummary(t *testing.T) {
	rec := httptest.NewRecorder()
	meta := pagination.Meta{Page: 1, Limit: 20, TotalItems: 4, TotalPages: 1}

	PaginatedWithSummary(rec, http.StatusOK, []string{"a", "b"}, meta, summaryStub{TotalSlots: 4, DoneSlots: 1})

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, mau 200", rec.Code)
	}

	body := decodeBody(t, rec.Body.Bytes())
	if _, ok := body["pagination"]; !ok {
		t.Fatalf("body harus punya pagination: %v", body)
	}

	summary, ok := body["summary"].(map[string]any)
	if !ok {
		t.Fatalf("body harus punya summary object: %v", body)
	}
	if summary["totalSlots"] != float64(4) || summary["doneSlots"] != float64(1) {
		t.Fatalf("summary = %v, mau totalSlots=4 doneSlots=1", summary)
	}
}

// TestPaginated_OmitsSummary memastikan Paginated biasa TIDAK membawa key
// summary — endpoint lain tak boleh berubah.
func TestPaginated_OmitsSummary(t *testing.T) {
	rec := httptest.NewRecorder()
	meta := pagination.Meta{Page: 1, Limit: 20, TotalItems: 2, TotalPages: 1}

	Paginated(rec, http.StatusOK, []string{"a", "b"}, meta)

	body := decodeBody(t, rec.Body.Bytes())
	if _, ok := body["summary"]; ok {
		t.Fatalf("Paginated tak boleh membawa summary: %v", body)
	}
}
