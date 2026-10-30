package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/internal/khatam/usecase"
	appmiddleware "qurafy-services/internal/middleware"
)

// stubPlanRepo hanya memenuhi lookup yang dipakai jalur Schedules.
type stubPlanRepo struct {
	repository.PlanRepository
}

func (stubPlanRepo) FindByIDForUser(ctx context.Context, id, userID string) (entity.KhatamPlan, bool, error) {
	return entity.KhatamPlan{
		ID:            id,
		UserID:        userID,
		Status:        entity.PlanStatusActive,
		StartDate:     timeutilToday(),
		TargetDate:    timeutilToday().AddDate(0, 0, 30),
		StartPosition: entity.ReadingPosition{Surah: 1, Verse: 1},
	}, true, nil
}

// stubScheduleRepo merekam tanggal yang diteruskan ke query.
type stubScheduleRepo struct {
	repository.ScheduleRepository
	fromDate *time.Time
}

func (s *stubScheduleRepo) MarkPastMissed(ctx context.Context, planID string, today time.Time) error {
	return nil
}

func (s *stubScheduleRepo) FindByPlanIDPaginated(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
	s.fromDate = fromDate

	return []entity.PlanSchedule{}, 0, nil
}

func timeutilToday() time.Time {
	now := time.Now().UTC()

	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
}

// Handler harus meneruskan query param `from` ke usecase. Nilai yang tidak
// dikenal ditolak sebagai 400 oleh usecase, bukan diabaikan diam-diam; tanpa
// param, perilaku lama (seluruh plan) tetap berlaku.
func TestSchedulesHandlerFromParam(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantStatus int
		wantFilter bool
	}{
		{
			name:       "tanpa from tidak memfilter",
			query:      "",
			wantStatus: http.StatusOK,
			wantFilter: false,
		},
		{
			name:       "from=today diteruskan sebagai filter",
			query:      "?from=today",
			wantStatus: http.StatusOK,
			wantFilter: true,
		},
		{
			name:       "from=today dengan status dan limit",
			query:      "?from=today&status=upcoming&limit=20",
			wantStatus: http.StatusOK,
			wantFilter: true,
		},
		{
			name:       "from tidak dikenal ditolak",
			query:      "?from=yesterday",
			wantStatus: http.StatusBadRequest,
			wantFilter: false,
		},
		{
			name:       "from kosong berarti tanpa filter",
			query:      "?from=",
			wantStatus: http.StatusOK,
			wantFilter: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schedules := &stubScheduleRepo{}
			svc := usecase.New(stubPlanRepo{}, schedules, nil, nil, nil)
			handler := New(svc)

			r := chi.NewRouter()
			r.Get("/plans/{id}/schedules", handler.Schedules)

			req := httptest.NewRequest(http.MethodGet, "/plans/plan-1/schedules"+tt.query, nil)
			req = req.WithContext(appmiddleware.WithPrincipal(req.Context(), appmiddleware.Principal{UserID: "user-1"}))
			rec := httptest.NewRecorder()

			r.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Fatalf("expected status %d, got %d with body %s", tt.wantStatus, rec.Code, rec.Body.String())
			}

			if got := schedules.fromDate != nil; got != tt.wantFilter {
				t.Errorf("filter aktif = %v, want %v", got, tt.wantFilter)
			}
		})
	}
}
