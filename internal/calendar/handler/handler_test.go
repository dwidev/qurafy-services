package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"qurafy-services/internal/calendar/entity"
	"qurafy-services/internal/calendar/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

type stubSource struct{}

func (stubSource) FindActivePlan(context.Context, string) (*entity.ActivePlan, error) {
	return nil, nil
}

func (stubSource) ListPersonalSchedules(context.Context, string, time.Time, time.Time) ([]entity.PersonalSchedule, error) {
	return nil, nil
}

func (stubSource) ListGroupSlots(context.Context, string, time.Time, time.Time) ([]entity.GroupSlot, error) {
	return nil, nil
}

func (stubSource) ListPauses(context.Context, string, time.Time, time.Time) ([]entity.PauseRange, error) {
	return nil, nil
}

func (stubSource) ListDailyStats(context.Context, string, time.Time, time.Time) ([]entity.DailyStatRow, error) {
	return nil, nil
}

func (stubSource) ListHabitEntries(context.Context, string, time.Time, time.Time, string) ([]entity.HabitEntryRow, error) {
	return nil, nil
}

func (stubSource) ListGroupInfos(context.Context, string) ([]entity.GroupInfoRow, error) {
	return nil, nil
}

func newHandler() *Handler {
	return New(usecase.New(stubSource{}))
}

func authedRequest(target string) *http.Request {
	req := httptest.NewRequest(http.MethodGet, target, nil)
	ctx := appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "user-1"})
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		panic(err)
	}
	ctx = timeutil.WithLocation(ctx, loc)
	return req.WithContext(ctx)
}

func TestGetDay_RequiresAuth(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/calendar/day", nil)

	newHandler().GetDay(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestGetDay_InvalidDate(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetDay(rec, authedRequest("/api/v1/calendar/day?date=2026-13-99"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Code != "INVALID_DATE_RANGE" {
		t.Errorf("code = %q, want INVALID_DATE_RANGE", body.Code)
	}
}

func TestGetDay_SuccessShape(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetDay(rec, authedRequest("/api/v1/calendar/day?date=2026-10-15"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var body struct {
		Code string `json:"code"`
		Data struct {
			Date      string            `json:"date"`
			Timezone  string            `json:"timezone"`
			Schedules []json.RawMessage `json:"schedules"`
			Counts    struct {
				Total int `json:"total"`
			} `json:"counts"`
			Plans  []json.RawMessage `json:"plans"`
			Totals struct {
				Seconds int `json:"seconds"`
			} `json:"totals"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if body.Code != "200" {
		t.Errorf("code = %q, want 200", body.Code)
	}
	if body.Data.Date != "2026-10-15" {
		t.Errorf("date = %q, want 2026-10-15", body.Data.Date)
	}
	if body.Data.Timezone != "Asia/Jakarta" {
		t.Errorf("timezone = %q, want Asia/Jakarta", body.Data.Timezone)
	}
	// Kosong harus [] bukan null.
	if body.Data.Schedules == nil {
		t.Error("schedules must serialize as [] not null")
	}
	if body.Data.Plans == nil {
		t.Error("plans must serialize as [] not null")
	}
	if body.Data.Counts.Total != 0 {
		t.Errorf("counts.total = %d, want 0", body.Data.Counts.Total)
	}
}

func TestGetCalendar_RequiresAuth(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/calendar", nil)

	newHandler().GetCalendar(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestGetCalendar_InvalidMonth(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetCalendar(rec, authedRequest("/api/v1/calendar?month=2026-99"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGetCalendar_RangeTooWide(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetCalendar(rec, authedRequest("/api/v1/calendar?from=2026-01-01&to=2026-02-20"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}

	var body struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body.Code != "CALENDAR_RANGE_TOO_WIDE" {
		t.Errorf("code = %q, want CALENDAR_RANGE_TOO_WIDE", body.Code)
	}
}

func TestGetCalendar_ReversedRange(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetCalendar(rec, authedRequest("/api/v1/calendar?from=2026-10-20&to=2026-10-01"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGetWeek_InvalidOffset(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetWeek(rec, authedRequest("/api/v1/calendar/week?weekOffset=abc"))

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", rec.Code)
	}
}

func TestGetWeek_SevenDays(t *testing.T) {
	rec := httptest.NewRecorder()
	newHandler().GetWeek(rec, authedRequest("/api/v1/calendar/week?date=2026-10-15"))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}

	var body struct {
		Data struct {
			WeekStart string            `json:"weekStart"`
			WeekEnd   string            `json:"weekEnd"`
			Days      []json.RawMessage `json:"days"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v", err)
	}

	if len(body.Data.Days) != 7 {
		t.Errorf("days = %d, want 7", len(body.Data.Days))
	}
	if body.Data.WeekStart != "2026-10-12" {
		t.Errorf("weekStart = %q, want 2026-10-12", body.Data.WeekStart)
	}
	if body.Data.WeekEnd != "2026-10-18" {
		t.Errorf("weekEnd = %q, want 2026-10-18", body.Data.WeekEnd)
	}
}

// Pastikan kontrak posisi terpadu dipatuhi: enam field selalu hadir.
func TestDaySchedule_PositionShape(t *testing.T) {
	raw, err := json.Marshal(quran.NewPosition(2, 142))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}

	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	for _, key := range []string{"page", "surah", "verse", "juz", "surahNameId", "surahNameArabic"} {
		if _, ok := m[key]; !ok {
			t.Errorf("position missing key %q", key)
		}
	}
}
