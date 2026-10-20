package repository

import (
	"context"
	"testing"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWithDerivedStatus mengunci aturan status plan turunan: plan dengan
// startDate di masa depan dibaca sebagai `upcoming`, sementara
// khatam_plans.status tetap `active`. Nilai ini tidak pernah dipersist, jadi
// tidak ada job transisi — plan otomatis terbaca `active` saat tanggalnya tiba.
func TestWithDerivedStatus(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	today := timeutil.Today(ctx)

	tests := []struct {
		name    string
		status  entity.PlanStatus
		start   time.Time
		want    entity.PlanStatus
		context string
	}{
		{
			name:    "start besok jadi upcoming",
			status:  entity.PlanStatusActive,
			start:   today.AddDate(0, 0, 1),
			want:    entity.PlanStatusUpcoming,
			context: "startDate > today pada plan active",
		},
		{
			name:    "start pekan depan jadi upcoming",
			status:  entity.PlanStatusActive,
			start:   today.AddDate(0, 0, 7),
			want:    entity.PlanStatusUpcoming,
			context: "startDate jauh di depan tetap upcoming",
		},
		{
			name:    "start hari ini tetap active",
			status:  entity.PlanStatusActive,
			start:   today,
			want:    entity.PlanStatusActive,
			context: "batas hari ini bukan upcoming",
		},
		{
			name:    "start kemarin tetap active",
			status:  entity.PlanStatusActive,
			start:   today.AddDate(0, 0, -1),
			want:    entity.PlanStatusActive,
			context: "plan yang sudah berjalan tidak disentuh",
		},
		{
			name:    "plan cancelled dengan start depan tetap cancelled",
			status:  entity.PlanStatusCancelled,
			start:   today.AddDate(0, 0, 1),
			want:    entity.PlanStatusCancelled,
			context: "status terminal tidak boleh ditimpa upcoming",
		},
		{
			name:    "plan completed dengan start depan tetap completed",
			status:  entity.PlanStatusCompleted,
			start:   today.AddDate(0, 0, 1),
			want:    entity.PlanStatusCompleted,
			context: "status terminal tidak boleh ditimpa upcoming",
		},
		{
			name:    "upcoming sudah upcoming tetap upcoming",
			status:  entity.PlanStatusUpcoming,
			start:   today.AddDate(0, 0, 3),
			want:    entity.PlanStatusUpcoming,
			context: "turunannya idempoten",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := withDerivedStatus(ctx, entity.KhatamPlan{Status: tt.status, StartDate: tt.start})

			if got.Status != tt.want {
				t.Errorf("%s: status = %q, mau %q", tt.context, got.Status, tt.want)
			}
		})
	}
}

// TestWithDerivedStatus_TimezoneAware memastikan perbandingan memakai batas hari
// kalender zona waktu pada context, bukan UTC mentah — startDate pada 23:00 lokal
// besok harus dibaca `upcoming` meski secara UTC masih hari ini.
func TestWithDerivedStatus_TimezoneAware(t *testing.T) {
	t.Parallel()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("gagal memuat zona waktu: %v", err)
	}

	ctx := timeutil.WithLocation(context.Background(), loc)

	// 23:00 waktu Jakarta besok → still tomorrow in the plan's own timezone.
	tomorrowLate := timeutil.Today(ctx).AddDate(0, 0, 1).Add(23 * time.Hour)

	got := withDerivedStatus(ctx, entity.KhatamPlan{
		Status:    entity.PlanStatusActive,
		StartDate: tomorrowLate,
	})

	if got.Status != entity.PlanStatusUpcoming {
		t.Errorf("startDate 23:00 lokal besok: status = %q, mau %q", got.Status, entity.PlanStatusUpcoming)
	}
}

// TestWithDerivedStatus_DoesNotMutateStoredStatus memastikan helper hanya
// mengubah salinan yang dikembalikan: status persisted (argumen) tetap `active`,
// supaya tidak ada jalur yang tanpa sengaja menulis `upcoming` ke khatam_plans.
func TestWithDerivedStatus_DoesNotMutateStoredStatus(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	plan := entity.KhatamPlan{
		Status:    entity.PlanStatusActive,
		StartDate: timeutil.Today(ctx).AddDate(0, 0, 1),
	}

	got := withDerivedStatus(ctx, plan)

	if got.Status != entity.PlanStatusUpcoming {
		t.Errorf("salinan harus upcoming, dapat %q", got.Status)
	}
	if plan.Status != entity.PlanStatusActive {
		t.Errorf("nilai asli termutasi jadi %q, mau tetap active", plan.Status)
	}
}
