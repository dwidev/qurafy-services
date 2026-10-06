package adapter

import (
	"context"
	"errors"
	"time"

	groupusecase "qurafy-services/internal/group/usecase"
	khatamrepo "qurafy-services/internal/khatam/repository"
	khatamusecase "qurafy-services/internal/khatam/usecase"
	"qurafy-services/pkg/apperror"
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
}

// NewGroupPersonalPlan builds the adapter.
func NewGroupPersonalPlan(plans khatamrepo.PlanRepository, khatam *khatamusecase.Service) *GroupPersonalPlan {
	return &GroupPersonalPlan{plans: plans, khatam: khatam}
}

var _ groupusecase.PersonalPlanManager = (*GroupPersonalPlan)(nil)

// PauseActivePlan pauses the reader's active personal plan. The window is a
// single bounded pause ending on the plan's own target date, so the reader is
// not pushed to choose a date during a group join.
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

	endDate := pauseEndDate(plan.TargetDate)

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

// pauseEndDate memilih ujung jeda: tanggal target rencana, tapi tidak melewati
// batas paket Free (5 hari) bila target masih jauh — jeda dihitung sebagai jeda
// biasa (BR-PAUSE), jadi panjangnya harus sah untuk paket terkecil.
func pauseEndDate(targetDate time.Time) time.Time {
	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)

	// Batas aman paket Free: 5 hari inklusif mulai hari ini.
	maxFree := today.AddDate(0, 0, 4)

	target := time.Date(targetDate.Year(), targetDate.Month(), targetDate.Day(), 0, 0, 0, 0, time.UTC)
	if target.After(maxFree) {
		return maxFree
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
