package usecase

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/database"
	quranpkg "qurafy-services/pkg/quran"
	redispkg "qurafy-services/pkg/redis"

	"github.com/google/uuid"
)

type Service struct {
	plans     repository.PlanRepository
	schedules repository.ScheduleRepository
	sessions  repository.SessionRepository
	tx        database.TxBeginner
	cache     redispkg.Store
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{plans: plans, schedules: schedules, sessions: sessions, tx: tx, cache: cache}
}

type CreatePlanInput struct {
	UserID        string
	Name          *string
	StartDate     time.Time
	TargetDate    time.Time
	StartPosition entity.ReadingPosition
	StartSource   entity.StartSource
}

func (s *Service) CreatePlan(ctx context.Context, input CreatePlanInput) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	if input.UserID == "" {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	if input.TargetDate.Before(input.StartDate) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be on or after start date")
	}

	if active, ok, err := s.plans.FindActiveByUserID(ctx, input.UserID); err != nil {
		if !errors.Is(err, sql.ErrNoRows) {
			return entity.KhatamPlan{}, nil, fmt.Errorf("check active plan: %w", err)
		}
	} else if ok && active.ID != "" {
		return entity.KhatamPlan{}, nil, apperror.New("KHATAM_PLAN_ALREADY_ACTIVE", "user already has an active khatam plan", 409)
	}

	// Resolve starting position ke (surah, ayah) kanonik, apapun bentuk input
	// dari klien: Surah+Ayat (paling presisi), Juz (presisi), atau Page
	// (approximate — lihat pkg/quran ApproxVerseForPage). §5.2 PRD.
	surah, ayah, err := resolveStartPosition(input.StartPosition)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	startPosition := EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})

	plan := entity.KhatamPlan{
		ID:            uuid.NewString(),
		UserID:        input.UserID,
		Name:          input.Name,
		StartPosition: startPosition,
		StartSource:   input.StartSource,
		StartDate:     normalizeDate(input.StartDate),
		TargetDate:    normalizeDate(input.TargetDate),
		Status:        entity.PlanStatusActive,
	}

	schedules, err := GenerateSchedules(plan.StartPosition, plan.StartDate, plan.TargetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	created, err := s.plans.Create(ctx, plan)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = created.ID
	}

	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return created, schedules, nil
}

func (s *Service) ActivePlan(ctx context.Context, userID string) (entity.KhatamPlan, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok {
		return entity.KhatamPlan{}, apperror.ErrInvalidRequest
	}

	today := normalizeDate(time.Now())
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	plan.StartPosition = EnrichPosition(plan.StartPosition)
	return plan, nil
}

func (s *Service) Detail(ctx context.Context, id string) (entity.KhatamPlan, error) {
	plan, ok, err := s.plans.FindByID(ctx, id)
	if err != nil {
		return entity.KhatamPlan{}, err
	}

	if !ok {
		return entity.KhatamPlan{}, apperror.ErrInvalidRequest
	}

	plan.StartPosition = EnrichPosition(plan.StartPosition)
	return plan, nil
}

func (s *Service) Schedules(ctx context.Context, planID string) ([]entity.PlanSchedule, error) {
	today := normalizeDate(time.Now())
	err := s.schedules.MarkPastMissed(ctx, planID, today)
	if err != nil {
		return []entity.PlanSchedule{}, err
	}

	schedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return nil, err
	}

	for i := range schedules {
		schedules[i].StartPosition = EnrichPosition(schedules[i].StartPosition)
		schedules[i].EndPosition = EnrichPosition(schedules[i].EndPosition)
	}

	return schedules, nil
}

func (s *Service) TodaySchedule(ctx context.Context, userID string) (entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindActiveByUserID(ctx, userID)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	today := normalizeDate(time.Now())
	err = s.schedules.MarkPastMissed(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_ACTIVE_PLAN", "no active khatam plan found", 404)
	}

	schedule, ok, err := s.schedules.FindTodayByPlanID(ctx, plan.ID, today)
	if err != nil {
		return entity.PlanSchedule{}, err
	}

	if !ok {
		return entity.PlanSchedule{}, apperror.New("KHATAM_NO_SCHEDULE_TODAY", "no schedule found for today", 404)
	}

	schedule.StartPosition = EnrichPosition(schedule.StartPosition)
	schedule.EndPosition = EnrichPosition(schedule.EndPosition)
	return schedule, nil
}

type CreateSessionInput struct {
	ScheduleID      string
	StartPosition   entity.ReadingPosition
	EndPosition     *entity.ReadingPosition
	StartedAt       time.Time
	EndedAt         *time.Time
	DurationSeconds *int
	RequestID       *string
}

func (s *Service) CreateSession(ctx context.Context, input CreateSessionInput) (entity.ReadingSession, error) {
	if input.ScheduleID == "" {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if input.StartPosition.Surah <= 0 || input.StartPosition.Verse <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "start_position.surah and start_position.verse are required")
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		idempotencyKey := "idempotency:" + *input.RequestID
		if exists, err := s.cache.Exists(ctx, idempotencyKey); err == nil && exists {
			return entity.ReadingSession{
				ScheduleID: input.ScheduleID,
				RequestID:  input.RequestID,
			}, nil
		}
	}

	session := entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   EnrichPosition(input.StartPosition),
		EndPosition:     enrichPositionPtr(input.EndPosition),
		StartedAt:       input.StartedAt,
		EndedAt:         input.EndedAt,
		DurationSeconds: input.DurationSeconds,
		RequestID:       input.RequestID,
	}

	created, err := s.sessions.Create(ctx, session)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	return created, nil
}

type CompleteScheduleInput struct {
	ScheduleID      string
	EndPosition     entity.ReadingPosition
	EndedAt         time.Time
	DurationSeconds int
	RequestID       *string
}

func (s *Service) CompleteSchedule(ctx context.Context, input CompleteScheduleInput) (entity.ReadingSession, error) {
	schedule, ok, err := s.schedules.FindByID(ctx, input.ScheduleID)
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if !ok {
		return entity.ReadingSession{}, apperror.ErrInvalidRequest
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		idempotencyKey := "idempotency:" + *input.RequestID
		if exists, err := s.cache.Exists(ctx, idempotencyKey); err == nil && exists {
			return entity.ReadingSession{
				ScheduleID: input.ScheduleID,
				RequestID:  input.RequestID,
			}, nil
		}
	}

	if input.EndPosition.Surah <= 0 || input.EndPosition.Verse <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "end_position.surah and end_position.verse are required")
	}

	inBoundary, err := withinBoundary(input.EndPosition, schedule.StartPosition, schedule.EndPosition)
	if err != nil {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "unable to validate reading position against schedule boundary")
	}

	if !inBoundary {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "reading position is outside schedule boundary")
	}

	if input.DurationSeconds <= 0 {
		return entity.ReadingSession{}, apperror.WithMessage(apperror.ErrInvalidRequest, "duration_seconds must be greater than zero")
	}

	startedAt := input.EndedAt.Add(-time.Duration(input.DurationSeconds) * time.Second)
	endPos := EnrichPosition(input.EndPosition)

	txn, err := s.tx.BeginTx(ctx)
	if err != nil {
		return entity.ReadingSession{}, fmt.Errorf("begin tx: %w", err)
	}
	defer txn.Rollback(ctx)

	ktx := repository.NewKhatamTx(txn.PgxTx())

	session, err := ktx.CreateSession(ctx, entity.ReadingSession{
		ID:              uuid.NewString(),
		ScheduleID:      input.ScheduleID,
		StartPosition:   schedule.StartPosition,
		EndPosition:     &endPos,
		StartedAt:       startedAt,
		EndedAt:         &input.EndedAt,
		DurationSeconds: &input.DurationSeconds,
		RequestID:       input.RequestID,
	})
	if err != nil {
		return entity.ReadingSession{}, err
	}

	if err := ktx.UpdateScheduleStatus(ctx, input.ScheduleID, entity.ScheduleStatusCompleted); err != nil {
		return entity.ReadingSession{}, err
	}

	if err := txn.Commit(ctx); err != nil {
		return entity.ReadingSession{}, fmt.Errorf("commit tx: %w", err)
	}

	if input.RequestID != nil && *input.RequestID != "" && s.cache != nil {
		_ = s.cache.Set(ctx, "idempotency:"+*input.RequestID, "1", 24*time.Hour)
	}

	return session, nil
}

func (s *Service) Regenerate(ctx context.Context, planID string, targetDate time.Time) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	plan, ok, err := s.plans.FindByID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if !ok {
		return entity.KhatamPlan{}, nil, apperror.ErrInvalidRequest
	}

	today := normalizeDate(time.Now())
	targetDate = normalizeDate(targetDate)

	if targetDate.Before(today) {
		return entity.KhatamPlan{}, nil, apperror.WithMessage(apperror.ErrInvalidRequest, "target date must be today or in the future")
	}

	resumePos := plan.StartPosition
	if lastCompleted, found, lookupErr := s.schedules.FindLastCompletedByPlanID(ctx, planID); lookupErr == nil && found {
		resumePos = nextPosition(lastCompleted.EndPosition)
	}

	if err := s.plans.UpdateTargetDate(ctx, planID, targetDate); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	if err := s.schedules.DeleteFutureByPlanID(ctx, planID, today); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	schedules, err := GenerateSchedules(resumePos, today, targetDate)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	existingSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	dayOffset := len(existingSchedules)

	for i := range schedules {
		schedules[i].ID = uuid.NewString()
		schedules[i].PlanID = planID
		schedules[i].DayNumber = dayOffset + i + 1
	}

	if err := s.schedules.CreateMany(ctx, schedules); err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	plan.TargetDate = targetDate

	allSchedules, err := s.schedules.FindByPlanID(ctx, planID)
	if err != nil {
		return entity.KhatamPlan{}, nil, err
	}

	return plan, allSchedules, nil
}

type UpdatePlanInput struct {
	PlanID     string
	TargetDate time.Time
}

func (s *Service) UpdatePlan(ctx context.Context, input UpdatePlanInput) (entity.KhatamPlan, []entity.PlanSchedule, error) {
	return s.Regenerate(ctx, input.PlanID, input.TargetDate)
}

func (s *Service) Cancel(ctx context.Context, planID string) error {
	return s.plans.UpdateStatus(ctx, planID, entity.PlanStatusCancelled)
}

// EnrichPosition mengisi field derived (Juz, Page, SurahName) dari sumber
// kebenaran Surah+Verse — BUKAN dari Page lagi (backend-requirements.md §2.7-§2.8).
// Juz presisi 100%. Page approximate (lihat pkg/quran.PageForGlobalIndex).
func EnrichPosition(pos entity.ReadingPosition) entity.ReadingPosition {
	if pos.Surah < 1 || pos.Verse < 1 {
		return pos
	}

	idx, err := quranpkg.GlobalVerseIndex(pos.Surah, pos.Verse)
	if err != nil {
		return pos
	}

	pos.Juz = quranpkg.JuzForGlobalIndex(idx)
	pos.Page = quranpkg.PageForGlobalIndex(idx)
	pos.SurahName = quranpkg.SurahByNumber(pos.Surah).NameEn

	return pos
}

func enrichPositionPtr(pos *entity.ReadingPosition) *entity.ReadingPosition {
	if pos == nil {
		return nil
	}

	enriched := EnrichPosition(*pos)
	return &enriched
}

// resolveStartPosition menerjemahkan input starting position klien (§5.2 PRD:
// Surah+Ayat, Juz, atau Page) ke (surah, ayah) kanonik.
//   - Surah+Ayat: dipakai langsung — paling presisi.
//   - Juz saja: dikonversi via boundary ayat presisi (quranpkg.JuzStart).
//   - Page saja: dikonversi via estimasi interpolasi (quranpkg.ApproxVerseForPage)
//     — APPROXIMATE, karena kita tidak simpan boundary ayat presis per halaman.
func resolveStartPosition(pos entity.ReadingPosition) (surah, ayah int, err error) {
	switch {
	case pos.Surah > 0 && pos.Verse > 0:
		return pos.Surah, pos.Verse, nil
	case pos.Juz > 0:
		return quranpkg.JuzStart(pos.Juz)
	case pos.Page > 0:
		return quranpkg.ApproxVerseForPage(pos.Page)
	default:
		return 0, 0, apperror.WithMessage(apperror.ErrInvalidRequest, "starting position requires surah+verse, juz, or page")
	}
}

// GenerateSchedules membangun satu PlanSchedule per hari dari start sampai
// akhir Al-Qur'an (An-Nas:6), dibagi rata secara AYAT (bukan page) antara
// startDate dan targetDate (inklusif). Sisa pembagian dialokasikan ke
// hari-hari PERTAMA, dan hari terakhir dijamin presisi landing di ayat 6236
// (backend-requirements.md §2.8). No overlap: hari berikutnya mulai dari
// ayat setelah akhir hari sebelumnya.
func GenerateSchedules(start entity.ReadingPosition, startDate, targetDate time.Time) ([]entity.PlanSchedule, error) {
	startIdx, err := quranpkg.GlobalVerseIndex(start.Surah, start.Verse)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "start position must resolve to a valid surah:verse")
	}

	days := daysInclusive(startDate, targetDate)
	if days <= 0 {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "date range must be at least one day")
	}

	remainingVerses := quranpkg.TotalVerses - startIdx + 1
	if remainingVerses < days {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "not enough remaining verses for the given date range")
	}

	baseVersesPerDay := remainingVerses / days
	remainder := remainingVerses % days // dialokasikan ke `remainder` hari PERTAMA

	schedules := make([]entity.PlanSchedule, 0, days)
	cursor := startIdx
	currentDate := normalizeDate(startDate)

	for day := 1; day <= days; day++ {
		verseCount := baseVersesPerDay
		if day <= remainder {
			verseCount++
		}

		dayStartIdx := cursor
		dayEndIdx := dayStartIdx + verseCount - 1

		startSurah, startAyah, err := quranpkg.VerseFromGlobalIndex(dayStartIdx)
		if err != nil {
			return nil, err
		}

		endSurah, endAyah, err := quranpkg.VerseFromGlobalIndex(dayEndIdx)
		if err != nil {
			return nil, err
		}

		schedules = append(schedules, entity.PlanSchedule{
			DayNumber:     day,
			ScheduledDate: currentDate,
			StartPosition: buildPositionFromVerse(startSurah, startAyah),
			EndPosition:   buildPositionFromVerse(endSurah, endAyah),
			// TODO: kalau entity.PlanSchedule sudah punya field VerseCount
			// (api-contract.md §3.9), set juga di sini: verseCount.
		})

		cursor = dayEndIdx + 1 // NO OVERLAP — hari berikutnya mulai dari ayat setelahnya
		currentDate = currentDate.Add(24 * time.Hour)
	}

	// Guard wajib: hari terakhir harus persis landing di An-Nas:6 (global index 6236).
	last := schedules[len(schedules)-1]

	lastIdx, err := quranpkg.GlobalVerseIndex(last.EndPosition.Surah, last.EndPosition.Verse)
	if err != nil {
		return nil, err
	}

	if lastIdx != quranpkg.TotalVerses {
		return nil, fmt.Errorf("schedule generation drift: last verse landed at global index %d, expected %d", lastIdx, quranpkg.TotalVerses)
	}

	return schedules, nil
}

func buildPositionFromVerse(surah, ayah int) entity.ReadingPosition {
	return EnrichPosition(entity.ReadingPosition{Surah: surah, Verse: ayah})
}

// nextPosition mengembalikan posisi 1 ayat setelah posisi yang diberikan —
// dipakai regenerate untuk resume dari ayat setelah bacaan terakhir yang
// sudah completed (bukan +1 page seperti sebelumnya).
func nextPosition(position entity.ReadingPosition) entity.ReadingPosition {
	idx, err := quranpkg.GlobalVerseIndex(position.Surah, position.Verse)
	if err != nil {
		return position
	}

	nextIdx := idx + 1
	if nextIdx > quranpkg.TotalVerses {
		nextIdx = quranpkg.TotalVerses
	}

	surah, ayah, err := quranpkg.VerseFromGlobalIndex(nextIdx)
	if err != nil {
		return position
	}

	return buildPositionFromVerse(surah, ayah)
}

func daysInclusive(startDate, targetDate time.Time) int {
	start := normalizeDate(startDate)
	target := normalizeDate(targetDate)

	return int(target.Sub(start).Hours()/24) + 1
}

func normalizeDate(v time.Time) time.Time {
	y, m, d := v.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// withinBoundary membandingkan posisi via GLOBAL VERSE INDEX, bukan Page —
// Page sekarang cuma approximate/display, tidak aman dipakai untuk validasi
// hard boundary completion (backend-requirements.md §2.2, §2.7-§2.8).
func withinBoundary(value, start, end entity.ReadingPosition) (bool, error) {
	valueIdx, err := quranpkg.GlobalVerseIndex(value.Surah, value.Verse)
	if err != nil {
		return false, err
	}

	startIdx, err := quranpkg.GlobalVerseIndex(start.Surah, start.Verse)
	if err != nil {
		return false, err
	}

	endIdx, err := quranpkg.GlobalVerseIndex(end.Surah, end.Verse)
	if err != nil {
		return false, err
	}

	return valueIdx >= startIdx && valueIdx <= endIdx, nil
}
