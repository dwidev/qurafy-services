package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

// schedulesSummary.remaining dan hasNext memberi mobile batas atas pagination
// tanpa perlu menghitung sendiri. Nilainya harus berasal dari hitungan yang
// sudah difilter from=today, bukan dari total seluruh plan.
func TestOverview_SchedulesSummaryRemainingAndHasNext(t *testing.T) {
	tests := []struct {
		name          string
		planTotal     int
		remaining     int
		rowsReturned  int
		wantRemaining int
		wantHasNext   bool
	}{
		{
			name: "sisa lebih banyak dari satu halaman",
			// Plan 40 hari, sudah jalan 13 hari, sisa 27. Overview mengirim 10.
			planTotal:     40,
			remaining:     27,
			rowsReturned:  10,
			wantRemaining: 27,
			wantHasNext:   true,
		},
		{
			name:          "seluruh sisa muat dalam satu halaman",
			planTotal:     40,
			remaining:     8,
			rowsReturned:  8,
			wantRemaining: 8,
			wantHasNext:   false,
		},
		{
			name:          "tidak ada sisa hari",
			planTotal:     40,
			remaining:     0,
			rowsReturned:  0,
			wantRemaining: 0,
			wantHasNext:   false,
		},
		{
			name: "sisa tepat sebanyak limit",
			// Tepat 10 baris: semua sudah terkirim, tidak ada halaman berikutnya.
			planTotal:     40,
			remaining:     10,
			rowsReturned:  10,
			wantRemaining: 10,
			wantHasNext:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			planRepo := &mockPlanRepo{
				findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
					return entity.KhatamPlan{
						ID:         id,
						UserID:     "user-1",
						Status:     entity.PlanStatusActive,
						StartDate:  timeutil.Today(ctx).AddDate(0, 0, -13),
						TargetDate: timeutil.Today(ctx).AddDate(0, 0, 27),
					}, true, nil
				},
				pausesFn: func(ctx context.Context, planID string) ([]entity.PlanPause, error) {
					return nil, nil
				},
			}

			scheduleRepo := &mockScheduleRepo{
				getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
					return tt.planTotal, 13, nil
				},
				getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
					// Ringkasan seluruh plan: sengaja berbeda dari sisa hari.
					return entity.PlanSchedulesSummary{
						Total:     tt.planTotal,
						Upcoming:  tt.planTotal - 13,
						Completed: 13,
					}, nil
				},
				findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
					return nil, nil
				},
				findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
					if fromDate == nil {
						t.Fatalf("fromDate nil: remaining akan dihitung atas seluruh plan")
					}

					rows := make([]entity.PlanSchedule, 0, tt.rowsReturned)
					for i := 0; i < tt.rowsReturned; i++ {
						rows = append(rows, entity.PlanSchedule{
							ID:            "sch-rem",
							DayNumber:     14 + i,
							ScheduledDate: timeutil.Today(ctx).AddDate(0, 0, i),
						})
					}

					return rows, tt.remaining, nil
				},
				findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
					return entity.PlanSchedule{}, false, nil
				},
			}

			svc := New(planRepo, scheduleRepo, nil, nil, nil)

			got, err := svc.Overview(context.Background(), "plan-1", "user-1")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if got.SchedulesSummary.Remaining != tt.wantRemaining {
				t.Errorf("remaining = %d, want %d", got.SchedulesSummary.Remaining, tt.wantRemaining)
			}

			if got.SchedulesSummary.HasNext != tt.wantHasNext {
				t.Errorf("hasNext = %v, want %v (baris=%d, sisa=%d)",
					got.SchedulesSummary.HasNext, tt.wantHasNext, tt.rowsReturned, tt.remaining)
			}

			// Field lama tidak boleh ikut berubah arti: total tetap seluruh plan.
			if got.SchedulesSummary.Total != tt.planTotal {
				t.Errorf("total = %d, want %d (seluruh plan)", got.SchedulesSummary.Total, tt.planTotal)
			}
		})
	}
}
