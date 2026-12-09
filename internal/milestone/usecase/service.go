package usecase

import (
	"context"
	"sort"
	"strings"
	"time"

	"qurafy-services/internal/milestone/entity"
	"qurafy-services/internal/milestone/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
)

type Service struct {
	repo repository.Repository
	tx   database.TxBeginner
}

func New(repo repository.Repository, tx database.TxBeginner) *Service {
	return &Service{repo: repo, tx: tx}
}

// Get returns the lifetime snapshot and lazily backfills readers whose rollup
// predates the feature. The backfill is idempotent and runs once per user.
func (s *Service) Get(ctx context.Context, userID string) (entity.Progress, error) {
	if userID == "" {
		return entity.Progress{}, apperror.ErrUnauthorized
	}

	tx, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.Progress{}, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	rollup, found, err := s.repo.FindRollup(ctx, tx, userID)
	if err != nil {
		return entity.Progress{}, err
	}

	// Jalan baca normal tidak menulis rollup. Hanya pengguna baru atau yang
	// belum di-backfill yang masuk ke jalur tulis/lock.
	if !found || rollup.BackfilledAt == nil {
		rollup, err = s.prepare(ctx, tx, userID)
		if err != nil {
			return entity.Progress{}, err
		}
	}

	sort.Ints(rollup.CompletedJuz)

	trophies, err := s.repo.ListTrophies(ctx, tx, userID)
	if err != nil {
		return entity.Progress{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return entity.Progress{}, err
	}

	return progressFrom(rollup, trophies), nil
}

// AwardSpecial unlocks one permanent special badge from outside a reading
// event, e.g. the Pro badge after a first payment. It returns true only when
// the badge was newly stored, so the caller can celebrate it exactly once.
func (s *Service) AwardSpecial(ctx context.Context, userID, code string) (bool, error) {
	if strings.TrimSpace(userID) == "" {
		return false, apperror.ErrUnauthorized
	}

	tx, err := s.tx.BeginTx(ctx)
	if err != nil {
		return false, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	unlocked, err := s.applyTrophies(ctx, tx, userID, map[string]time.Time{
		strings.TrimSpace(code): time.Now().UTC(),
	})
	if err != nil {
		return false, err
	}

	if err := tx.Commit(ctx); err != nil {
		return false, err
	}

	return len(unlocked) > 0, nil
}

// Overlay returns the same ladder values without the full trophy shelf, for
// idempotent session replays that must not re-fire an overlay.
func (s *Service) Overlay(ctx context.Context, userID string) (entity.Overlay, error) {
	progress, err := s.Get(ctx, userID)
	if err != nil {
		return entity.Overlay{}, err
	}

	return overlayFrom(progress, nil), nil
}

// Prepare backfills once, before the reading event is written. The caller then
// evaluates against this pre-event snapshot, so the first event of a reader
// still produces the badges it just earned instead of swallowing them in the
// backfill.
func (s *Service) Prepare(ctx context.Context, tx database.Tx, userID string) error {
	_, err := s.prepare(ctx, tx, userID)
	return err
}

func (s *Service) prepare(ctx context.Context, tx database.Tx, userID string) (entity.Rollup, error) {
	rollup, err := s.repo.EnsureRollup(ctx, tx, userID)
	if err != nil {
		return entity.Rollup{}, err
	}

	if rollup.BackfilledAt == nil {
		if err := s.backfill(ctx, tx, &rollup); err != nil {
			return entity.Rollup{}, err
		}
	}

	sort.Ints(rollup.CompletedJuz)

	return rollup, nil
}

func progressFrom(rollup entity.Rollup, trophies []entity.SpecialTrophy) entity.Progress {
	completedJuz := append([]int(nil), rollup.CompletedJuz...)
	if completedJuz == nil {
		completedJuz = []int{}
	}

	if trophies == nil {
		trophies = []entity.SpecialTrophy{}
	}

	return entity.Progress{
		JuzCompleted:       len(completedJuz),
		CompletedJuz:       completedJuz,
		SchedulesCompleted: rollup.SchedulesCompleted,
		KhatamCount:        rollup.KhatamCount,
		LongestStreakDays:  rollup.LongestStreakDays,
		SpecialUnlocked:    trophies,
	}
}

func overlayFrom(progress entity.Progress, newlyUnlocked []string) entity.Overlay {
	if newlyUnlocked == nil {
		newlyUnlocked = []string{}
	}

	return entity.Overlay{
		NewlyUnlocked:      newlyUnlocked,
		JuzCompleted:       progress.JuzCompleted,
		SchedulesCompleted: progress.SchedulesCompleted,
		KhatamCount:        progress.KhatamCount,
		LongestStreakDays:  progress.LongestStreakDays,
	}
}
