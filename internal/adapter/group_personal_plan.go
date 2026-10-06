package adapter

import (
	"context"
	"errors"
	"time"

	groupusecase "qurafy-services/internal/group/usecase"
	khatamrepo "qurafy-services/internal/khatam/repository"
	khatamusecase "qurafy-services/internal/khatam/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// GroupPersonalPlan menyambungkan Khatam Bareng ke domain rencana pribadi
// khatam (BR-GROUP-4, BR-GROUP-12, BR-GROUP-13): ketika anggota bergabung dan
// memilih "pause", ia menjeda rencana pribadi aktifnya. Kelompok tidak pernah
// memaksa; ini tindakan yang dipilih anggota.
//
// Jeda mengikuti kuota paket apa adanya: kegagalan kuota khatam dipetakan ke
// PAUSE_QUOTA_EXCEEDED supaya klien grup mengenali satu kode (docs/features/
// khatam-group.md §6.8). Bila tidak ada rencana aktif, tidak ada yang dijeda.
type GroupPersonalPlan struct {
	plans  khatamrepo.PlanRepository
	khatam *khatamusecase.Service
	tiers  entitlement.Resolver
}

// NewGroupPersonalPlan builds the adapter. The tier resolver is the member's
// own package: the pause window is bounded by the member's pause quota, not the
// group host's.
func NewGroupPersonalPlan(
	plans khatamrepo.PlanRepository,
	khatam *khatamusecase.Service,
	tiers entitlement.Resolver,
) *GroupPersonalPlan {
	return &GroupPersonalPlan{plans: plans, khatam: khatam, tiers: tiers}
}

var _ groupusecase.PersonalPlanManager = (*GroupPersonalPlan)(nil)

// PauseActivePlan pauses the reader's active personal plan. The window is a
// single bounded pause ending on the plan's own target date, capped by the
// reader's package pause limit so the pause is always a valid one for their
// tier; the reader is not pushed to choose a date during a group join.
func (a *GroupPersonalPlan) PauseActivePlan(ctx context.Context, userID string) error {
	if a.khatam == nil || a.plans == nil || userID == "" {
		return nil
	}

	plan, found, err := a.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	// Sudah berhenti sementara: jangan menumpuk jeda (join berulang tidak
	// menghabiskan kuota berkali-kali).
	if plan.IsPaused {
		return nil
	}

	limits, err := a.tiers.Limits(ctx, userID)
	if err != nil {
		return err
	}

	// "Hari ini" mengikuti zona pemanggil (X-Timezone), sama seperti khatam
	// Pause (timeutil.Today). Memakai UTC di sini bisa memundurkan tanggal satu
	// hari di WIB pagi dan membuat jeda ditolak sebagai endDate < startDate.
	today := timeutil.Today(ctx)
	endDate := pauseEndDate(today, plan.TargetDate, limits.PauseMaxDays)

	if _, err := a.khatam.Pause(ctx, khatamusecase.PauseInput{
		PlanID:  plan.ID,
		UserID:  userID,
		EndDate: endDate,
	}); err != nil {
		if isPauseQuotaError(err) {
			return apperror.ErrPauseQuotaExceeded
		}
		return err
	}

	return nil
}

// pauseEndDate memilih ujung jeda: tanggal target rencana, dijepit agar tidak
// melewati kuota panjang jeda paket. maxDays = 0 berarti tanpa batas (Pro), dan
// jeda boleh berjalan sampai tanggal target. Batas bawah tetap hari ini supaya
// endDate tidak pernah di belakang titik mulai.
func pauseEndDate(today, targetDate time.Time, maxDays int) time.Time {
	today = timeutil.DateOnly(today)
	target := timeutil.DateOnly(targetDate)

	if maxDays > 0 {
		// Batas aman paket: maxDays hari inklusif mulai hari ini.
		last := today.AddDate(0, 0, maxDays-1)
		if target.After(last) {
			return last
		}
	}

	if target.Before(today) {
		return today
	}

	return target
}

// isPauseQuotaError mengenali kegagalan kuota jeda dari domain khatam.
func isPauseQuotaError(err error) bool {
	code := apperror.As(err).Code
	switch code {
	case "PAUSE_DURATION_EXCEEDED", "PAUSE_COUNT_EXCEEDED", "PAUSE_TOTAL_SHIFT_EXCEEDED":
		return true
	default:
		// Sentinel lain tetap diteruskan apa adanya.
		return errors.Is(err, apperror.ErrPauseQuotaExceeded)
	}
}
