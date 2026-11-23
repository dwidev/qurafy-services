package usecase

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

// Layar detail menampilkan sisa perjalanan, bukan riwayat. Sebelumnya overview
// memakai fromDate nil sehingga 10 baris pertama selalu hari 1..10: untuk plan
// yang sudah berjalan lama, hari ini tidak pernah muncul dan user hanya melihat
// hari-hari `missed` yang sudah lewat.
//
// Test ini mengunci dua hal: filter benar-benar dikirim, dan tanggalnya hari ini.
func TestOverview_SchedulesStartFromToday(t *testing.T) {
	var capturedFrom *time.Time
	var capturedStatus string

	planRepo := &mockPlanRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.KhatamPlan, bool, error) {
			return entity.KhatamPlan{
				ID:         id,
				UserID:     "user-1",
				Status:     entity.PlanStatusActive,
				StartDate:  timeutil.Today(ctx).AddDate(0, 0, -20),
				TargetDate: timeutil.Today(ctx).AddDate(0, 0, 20),
			}, true, nil
		},
		pausesFn: func(ctx context.Context, planID string) ([]entity.PlanPause, error) {
			return nil, nil
		},
	}

	scheduleRepo := &mockScheduleRepo{
		getProgressStatsFn: func(ctx context.Context, planID string) (int, int, error) {
			return 40, 20, nil
		},
		getSchedulesSummaryFn: func(ctx context.Context, planID string) (entity.PlanSchedulesSummary, error) {
			return entity.PlanSchedulesSummary{Total: 40, Upcoming: 20, Completed: 20}, nil
		},
		findConsistencyFn: func(ctx context.Context, planID string) ([]entity.ScheduleConsistency, error) {
			return nil, nil
		},
		findPaginatedFn: func(ctx context.Context, planID string, limit, offset int, status string, fromDate *time.Time) ([]entity.PlanSchedule, int, error) {
			capturedFrom = fromDate
			capturedStatus = status

			// Kegagalan yang dicegah: tanpa filter, query mengembalikan hari 1..10
			// yang seluruhnya sudah lewat.
			if fromDate == nil {
				return []entity.PlanSchedule{
					{ID: "sch-1", DayNumber: 1, ScheduledDate: timeutil.Today(ctx).AddDate(0, 0, -20)},
				}, 1, nil
			}

			return []entity.PlanSchedule{
				{ID: "sch-21", DayNumber: 21, ScheduledDate: timeutil.Today(ctx)},
			}, 20, nil
		},
		findTodayFn: func(ctx context.Context, planID string, date time.Time) (entity.PlanSchedule, bool, error) {
			return entity.PlanSchedule{ID: "sch-21", DayNumber: 21, ScheduledDate: date}, true, nil
		},
	}

	svc := New(planRepo, scheduleRepo, nil, nil, nil)

	if _, err := svc.Overview(context.Background(), "plan-1", "user-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if capturedFrom == nil {
		t.Fatal("fromDate nil: overview masih mengirim 10 hari pertama, bukan mulai hari ini")
	}

	want := timeutil.Today(context.Background()).Format("2006-01-02")
	if got := capturedFrom.Format("2006-01-02"); got != want {
		t.Errorf("fromDate = %s, want hari ini (%s)", got, want)
	}

	// Filter status harus tetap "all": pemotongan hari dilakukan oleh fromDate,
	// bukan dengan membuang baris yang belum selesai.
	if capturedStatus != "all" {
		t.Errorf("status = %q, want %q", capturedStatus, "all")
	}
}
