package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"qurafy-services/db/generated"
	"qurafy-services/internal/analytics/entity"
	"qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

type analyticsRepository struct {
	db generated.DBTX
}

func NewAnalyticsRepository(db generated.DBTX) AnalyticsRepository {
	return &analyticsRepository{db: db}
}

func (r *analyticsRepository) FindSummary(ctx context.Context, userID string, today time.Time) (entity.Summary, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return entity.Summary{}, err
	}

	queries := generated.New(r.db)
	streak, err := queries.FindUserReadingStreak(ctx, parsedUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Summary{}, nil
		}
		return entity.Summary{}, err
	}

	// Total baca (durasi/halaman/ayat/sesi) diambil dari user_daily_reading_stats
	// yang menjumlahkan personal + group — konsisten dengan monthly/yearly/
	// comparison. Streak, active days, khatam completed, dan lastActiveDate tetap
	// dari user_reading_streaks (personal; BR-GROUP-12).
	totals, tErr := queries.GetUserDailyStatsTotals(ctx, parsedUUID)
	if tErr != nil {
		return entity.Summary{}, tErr
	}

	summary := entity.Summary{
		TotalReading:         entity.NewDuration(int(totals.TotalDurationSeconds)),
		TotalPagesRead:       int(totals.TotalPagesRead),
		TotalVersesRead:      int(totals.TotalVersesRead),
		TotalSessionsCount:   int(totals.TotalSessionsCount),
		TotalKhatamCompleted: int(streak.TotalKhatamCompleted),
		TotalActiveDays:      int(streak.TotalActiveDays),
		CurrentStreak:        int(streak.CurrentStreak),
		LongestStreak:        int(streak.LongestStreak),
	}

	if streak.LastActiveDate.Valid {
		dateStr := streak.LastActiveDate.Time.Format("2006-01-02")
		summary.LastActiveDate = &dateStr
	}

	return summary, nil
}

func (r *analyticsRepository) FindSummaryRange(ctx context.Context, userID string, today, startDate, endDate time.Time) (entity.Summary, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return entity.Summary{}, err
	}

	queries := generated.New(r.db)
	streak, err := queries.FindUserReadingStreak(ctx, parsedUUID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return entity.Summary{}, nil
		}
		return entity.Summary{}, err
	}

	totals, tErr := queries.GetUserDailyStatsTotalsRange(ctx, generated.GetUserDailyStatsTotalsRangeParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: startDate, Valid: true},
		ActivityDate_2: pgtype.Date{Time: endDate, Valid: true},
	})
	if tErr != nil {
		return entity.Summary{}, tErr
	}

	summary := entity.Summary{
		TotalReading:         entity.NewDuration(int(totals.TotalDurationSeconds)),
		TotalPagesRead:       int(totals.TotalPagesRead),
		TotalVersesRead:      int(totals.TotalVersesRead),
		TotalSessionsCount:   int(totals.TotalSessionsCount),
		TotalKhatamCompleted: int(streak.TotalKhatamCompleted),
		TotalActiveDays:      int(streak.TotalActiveDays),
		CurrentStreak:        int(streak.CurrentStreak),
		LongestStreak:        int(streak.LongestStreak),
	}

	if streak.LastActiveDate.Valid {
		dateStr := streak.LastActiveDate.Time.Format("2006-01-02")
		summary.LastActiveDate = &dateStr
	}

	return summary, nil
}

func (r *analyticsRepository) FindDailyStatsRange(ctx context.Context, userID string, startDate, endDate time.Time) ([]entity.DailyStat, entity.TimeDistribution, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return nil, entity.TimeDistribution{}, err
	}

	queries := generated.New(r.db)
	rows, err := queries.FindUserDailyReadingStatsRange(ctx, generated.FindUserDailyReadingStatsRangeParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: startDate, Valid: true},
		ActivityDate_2: pgtype.Date{Time: endDate, Valid: true},
	})
	if err != nil {
		return nil, entity.TimeDistribution{}, err
	}

	dailyStats := make([]entity.DailyStat, 0, len(rows))
	totalDist := entity.TimeDistribution{}

	for _, row := range rows {
		stat := entity.DailyStat{
			Date:         row.ActivityDate.Time.Format("2006-01-02"),
			Scope:        row.Scope,
			Duration:     entity.NewDuration(int(row.TotalDurationSeconds)),
			PagesRead:    int(row.TotalPagesRead),
			VersesRead:   int(row.TotalVersesRead),
			SessionCount: int(row.SessionCount),
			IsTargetMet:  row.IsTargetMet,
		}
		dailyStats = append(dailyStats, stat)

		var distMap map[string]int
		if len(row.TimeDistribution) > 0 {
			if err := json.Unmarshal(row.TimeDistribution, &distMap); err == nil {
				totalDist.Subuh += distMap["subuh"]
				totalDist.Dhuha += distMap["dhuha"]
				totalDist.Dzuhur += distMap["dzuhur"]
				totalDist.Ashar += distMap["ashar"]
				totalDist.Maghrib += distMap["maghrib"]
				totalDist.Isya += distMap["isya"]
				totalDist.Night += distMap["night"]
			}
		}
	}

	return dailyStats, totalDist, nil
}

// FindTimeDistributionAggregate folds a date range's daily rollups into a single
// row in SQL. Unlike FindDailyStatsRange it never carries the per-day rows back,
// so a wide period (month/year/all-time) costs one indexed aggregate rather than
// one row per active day in the application.
func (r *analyticsRepository) FindTimeDistributionAggregate(ctx context.Context, userID string, startDate, endDate time.Time) (entity.TimeDistributionAggregate, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return entity.TimeDistributionAggregate{}, err
	}

	row, err := generated.New(r.db).FindUserTimeDistributionAggregate(ctx, generated.FindUserTimeDistributionAggregateParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: startDate, Valid: true},
		ActivityDate_2: pgtype.Date{Time: endDate, Valid: true},
	})
	if err != nil {
		return entity.TimeDistributionAggregate{}, err
	}

	return entity.TimeDistributionAggregate{
		TotalSeconds: int(row.TotalSeconds),
		TotalPages:   int(row.TotalPages),
		Distribution: entity.TimeDistribution{
			Subuh:   int(row.Subuh),
			Dhuha:   int(row.Dhuha),
			Dzuhur:  int(row.Dzuhur),
			Ashar:   int(row.Ashar),
			Maghrib: int(row.Maghrib),
			Isya:    int(row.Isya),
			Night:   int(row.Night),
		},
	}, nil
}

func (r *analyticsRepository) GetComparison(
	ctx context.Context,
	userID string,
	thisWeekStart, thisWeekEnd,
	lastWeekStart, lastWeekEnd,
	thisMonthStart, thisMonthEnd,
	lastMonthStart, lastMonthEnd time.Time,
) (entity.Comparison, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return entity.Comparison{}, err
	}

	queries := generated.New(r.db)

	tw, err := queries.GetDailyStatsComparisonAggregates(ctx, generated.GetDailyStatsComparisonAggregatesParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: thisWeekStart, Valid: true},
		ActivityDate_2: pgtype.Date{Time: thisWeekEnd, Valid: true},
	})
	if err != nil {
		return entity.Comparison{}, err
	}

	lw, err := queries.GetDailyStatsComparisonAggregates(ctx, generated.GetDailyStatsComparisonAggregatesParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: lastWeekStart, Valid: true},
		ActivityDate_2: pgtype.Date{Time: lastWeekEnd, Valid: true},
	})
	if err != nil {
		return entity.Comparison{}, err
	}

	tm, err := queries.GetDailyStatsComparisonAggregates(ctx, generated.GetDailyStatsComparisonAggregatesParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: thisMonthStart, Valid: true},
		ActivityDate_2: pgtype.Date{Time: thisMonthEnd, Valid: true},
	})
	if err != nil {
		return entity.Comparison{}, err
	}

	lm, err := queries.GetDailyStatsComparisonAggregates(ctx, generated.GetDailyStatsComparisonAggregatesParams{
		UserID:         parsedUUID,
		ActivityDate:   pgtype.Date{Time: lastMonthStart, Valid: true},
		ActivityDate_2: pgtype.Date{Time: lastMonthEnd, Valid: true},
	})
	if err != nil {
		return entity.Comparison{}, err
	}

	return entity.Comparison{
		ThisWeek: entity.PeriodStats{
			Duration:     entity.NewDuration(int(tw.DurationSeconds)),
			PagesRead:    tw.PagesRead,
			SessionCount: tw.SessionCount,
		},
		LastWeek: entity.PeriodStats{
			Duration:     entity.NewDuration(int(lw.DurationSeconds)),
			PagesRead:    lw.PagesRead,
			SessionCount: lw.SessionCount,
		},
		ThisMonth: entity.PeriodStats{
			Duration:     entity.NewDuration(int(tm.DurationSeconds)),
			PagesRead:    tm.PagesRead,
			SessionCount: tm.SessionCount,
		},
		LastMonth: entity.PeriodStats{
			Duration:     entity.NewDuration(int(lm.DurationSeconds)),
			PagesRead:    lm.PagesRead,
			SessionCount: lm.SessionCount,
		},
	}, nil
}

func (r *analyticsRepository) FindRecentSessions(ctx context.Context, userID string, limit int) ([]entity.RecentSession, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	queries := generated.New(r.db)
	rows, err := queries.FindRecentReadingSessionsByUserID(ctx, generated.FindRecentReadingSessionsByUserIDParams{
		UserID: parsedUUID,
		Limit:  int32(limit),
	})
	if err != nil {
		return nil, err
	}

	sessions := make([]entity.RecentSession, 0, len(rows))
	for _, row := range rows {
		var startPos entity.ReadingPosition
		_ = json.Unmarshal(row.StartPosition, &startPos)

		var endPos *entity.ReadingPosition
		if len(row.EndPosition) > 0 {
			var ep entity.ReadingPosition
			if err := json.Unmarshal(row.EndPosition, &ep); err == nil {
				endPos = &ep
			}
		}

		pagesRead := 0
		versesRead := 0
		if endPos != nil {
			startIdx, sErr := quran.GlobalVerseIndex(startPos.Surah, startPos.Verse)
			endIdx, eErr := quran.GlobalVerseIndex(endPos.Surah, endPos.Verse)
			if sErr == nil && eErr == nil && endIdx >= startIdx {
				versesRead = endIdx - startIdx + 1
				startPage := quran.PageForGlobalIndex(startIdx)
				endPage := quran.PageForGlobalIndex(endIdx)
				pagesRead = endPage - startPage + 1
				if pagesRead < 1 {
					pagesRead = 1
				}
			}
		}

		var endedAt *time.Time
		if row.EndedAt.Valid {
			t := row.EndedAt.Time
			endedAt = &t
		}

		dur := 0
		if row.DurationSeconds.Valid {
			dur = int(row.DurationSeconds.Int32)
		}

		titleStr := "Target Khatam"
		if row.Title.Valid && row.Title.String != "" {
			titleStr = row.Title.String
		}
		if row.Scope == "group" {
			titleStr = "Khatam Bareng"
		}

		sessions = append(sessions, entity.RecentSession{
			ID:            formatUUID(row.SessionID),
			Scope:         row.Scope,
			PlanID:        formatUUID(row.PlanID),
			ScheduleID:    formatUUID(row.ScheduleID),
			Title:         titleStr,
			DayNumber:     int(row.DayNumber),
			StartedAt:     row.StartedAt.Time,
			EndedAt:       endedAt,
			Duration:      entity.NewDuration(dur),
			StartPosition: startPos,
			EndPosition:   endPos,
			PagesRead:     pagesRead,
			VersesRead:    versesRead,
			IsCompleted:   row.IsCompleted,
		})
	}

	return sessions, nil
}

func (r *analyticsRepository) FindCompletedPlans(ctx context.Context, userID string) ([]entity.CompletedPlan, error) {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return nil, err
	}

	queries := generated.New(r.db)
	rows, err := queries.FindCompletedKhatamPlansByUserID(ctx, parsedUUID)
	if err != nil {
		return nil, err
	}

	plans := make([]entity.CompletedPlan, 0, len(rows))
	for _, row := range rows {
		name := "Target Khatam"
		if row.Name.Valid && row.Name.String != "" {
			name = row.Name.String
		}

		completedAt := time.Now()
		if row.CompletedAt.Valid {
			completedAt = row.CompletedAt.Time
		}

		plans = append(plans, entity.CompletedPlan{
			ID:           formatUUID(row.ID),
			Title:        name,
			TotalDays:    int(row.TotalDays),
			TotalReading: entity.NewDuration(int(row.TotalReadingSeconds)),
			CompletedAt:  completedAt,
		})
	}

	return plans, nil
}

func (r *analyticsRepository) RecordSessionRollup(
	ctx context.Context,
	userID string,
	activityDate time.Time,
	durationSeconds, pagesRead, versesRead int,
	windowKey string,
	pauseRanges entity.PauseRanges,
) error {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return err
	}

	actDate := timeutil.DateOnly(activityDate)
	queries := generated.New(r.db)

	distMap := map[string]int{
		"subuh": 0, "dhuha": 0, "dzuhur": 0,
		"ashar": 0, "maghrib": 0, "isya": 0, "night": 0,
	}

	// Baca baris rollup PERSONAL hari ini (bukan grup). Tanpa scope, query bisa
	// mengambil baris scope='group' dan mencemari timeDistribution personal.
	existingDaily, err := queries.FindUserDailyReadingStatsByDateAndScope(ctx, generated.FindUserDailyReadingStatsByDateAndScopeParams{
		UserID:       parsedUUID,
		ActivityDate: pgtype.Date{Time: actDate, Valid: true},
		Scope:        "personal",
	})
	if err == nil && len(existingDaily.TimeDistribution) > 0 {
		_ = json.Unmarshal(existingDaily.TimeDistribution, &distMap)
	}

	if _, ok := distMap[windowKey]; ok {
		distMap[windowKey] += durationSeconds
	} else {
		distMap["subuh"] += durationSeconds
	}

	distJSON, _ := json.Marshal(distMap)

	_, err = queries.UpsertUserDailyReadingStats(ctx, generated.UpsertUserDailyReadingStatsParams{
		UserID:               parsedUUID,
		ActivityDate:         pgtype.Date{Time: actDate, Valid: true},
		Scope:                "personal",
		TotalDurationSeconds: int32(durationSeconds),
		TotalPagesRead:       int32(pagesRead),
		TotalVersesRead:      int32(versesRead),
		SessionCount:         1,
		IsTargetMet:          false,
		TimeDistribution:     distJSON,
		TimeDistribution_2:   distJSON,
	})
	if err != nil {
		return err
	}

	existingStreak, sErr := queries.FindUserReadingStreak(ctx, parsedUUID)
	currentStreak := 1
	longestStreak := 1
	totalReadingSeconds := durationSeconds
	totalPagesRead := pagesRead
	totalVersesRead := versesRead
	totalSessionsCount := 1
	totalActiveDays := 1

	if sErr == nil {
		totalReadingSeconds += int(existingStreak.TotalReadingSeconds)
		totalPagesRead += int(existingStreak.TotalPagesRead)
		totalVersesRead += int(existingStreak.TotalVersesRead)
		totalSessionsCount += int(existingStreak.TotalSessionsCount)
		totalActiveDays = int(existingStreak.TotalActiveDays)
		longestStreak = int(existingStreak.LongestStreak)
		currentStreak = int(existingStreak.CurrentStreak)

		var lastActive *time.Time
		if existingStreak.LastActiveDate.Valid {
			day := timeutil.DateOnly(existingStreak.LastActiveDate.Time)
			lastActive = &day
		}

		currentStreak, longestStreak, totalActiveDays = nextReadingStreak(
			currentStreak, longestStreak, totalActiveDays, lastActive, actDate, pauseRanges,
		)
	}

	// TotalKhatamCompleted is carried only because the insert needs every
	// column; on conflict the query keeps the stored value. This upsert runs on
	// every reading session and cannot know how many khatam the reader has
	// finished, so it must never decide that number. The counter belongs to
	// IncrementUserKhatamCompleted alone.
	_, err = queries.UpsertUserReadingStreak(ctx, generated.UpsertUserReadingStreakParams{
		UserID:               parsedUUID,
		CurrentStreak:        int32(currentStreak),
		LongestStreak:        int32(longestStreak),
		TotalReadingSeconds:  int32(totalReadingSeconds),
		TotalPagesRead:       int32(totalPagesRead),
		TotalVersesRead:      int32(totalVersesRead),
		TotalSessionsCount:   int32(totalSessionsCount),
		TotalKhatamCompleted: 0,
		TotalActiveDays:      int32(totalActiveDays),
		LastActiveDate:       pgtype.Date{Time: actDate, Valid: true},
	})

	return err
}

func (r *analyticsRepository) RecordGroupSessionRollup(
	ctx context.Context,
	userID string,
	activityDate time.Time,
	durationSeconds, pagesRead, versesRead int,
	windowKey string,
) error {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return err
	}

	actDate := timeutil.DateOnly(activityDate)
	queries := generated.New(r.db)

	distMap := map[string]int{
		"subuh": 0, "dhuha": 0, "dzuhur": 0,
		"ashar": 0, "maghrib": 0, "isya": 0, "night": 0,
	}

	existing, err := queries.FindUserDailyReadingStatsByDateAndScope(ctx, generated.FindUserDailyReadingStatsByDateAndScopeParams{
		UserID:       parsedUUID,
		ActivityDate: pgtype.Date{Time: actDate, Valid: true},
		Scope:        "group",
	})
	if err == nil && len(existing.TimeDistribution) > 0 {
		_ = json.Unmarshal(existing.TimeDistribution, &distMap)
	}

	if _, ok := distMap[windowKey]; ok {
		distMap[windowKey] += durationSeconds
	} else {
		distMap["subuh"] += durationSeconds
	}

	distJSON, _ := json.Marshal(distMap)

	// Scope grup: hanya menulis baris rollup scope='group'. Streak pribadi
	// sengaja TIDAK disentuh — bacaan grup bukan disiplin pribadi (BR-GROUP-12).
	_, err = queries.UpsertUserDailyReadingStats(ctx, generated.UpsertUserDailyReadingStatsParams{
		UserID:               parsedUUID,
		ActivityDate:         pgtype.Date{Time: actDate, Valid: true},
		Scope:                "group",
		TotalDurationSeconds: int32(durationSeconds),
		TotalPagesRead:       int32(pagesRead),
		TotalVersesRead:      int32(versesRead),
		SessionCount:         1,
		IsTargetMet:          false,
		TimeDistribution:     distJSON,
		TimeDistribution_2:   distJSON,
	})

	return err
}

func (r *analyticsRepository) RecordTargetMet(ctx context.Context, userID string, activityDate time.Time) error {
	parsedUUID, err := parseUUID(userID)
	if err != nil {
		return err
	}

	actDate := timeutil.DateOnly(activityDate)
	queries := generated.New(r.db)

	return queries.SetDailyTargetMet(ctx, generated.SetDailyTargetMetParams{
		UserID:       parsedUUID,
		ActivityDate: pgtype.Date{Time: actDate, Valid: true},
		Scope:        "personal",
	})
}

func (r *analyticsRepository) RecordPlanCompleted(
	ctx context.Context,
	userID string,
	planID string,
	completedAt time.Time,
	totalReadingSeconds, totalDays int,
) error {
	userUUID, err := parseUUID(userID)
	if err != nil {
		return err
	}

	planUUID, err := parseUUID(planID)
	if err != nil {
		return err
	}

	queries := generated.New(r.db)

	err = queries.CompleteKhatamPlanWithStats(ctx, generated.CompleteKhatamPlanWithStatsParams{
		ID:                  planUUID,
		CompletedAt:         pgtype.Timestamptz{Time: completedAt, Valid: true},
		TotalReadingSeconds: int32(totalReadingSeconds),
		TotalDays:           int32(totalDays),
	})
	if err != nil {
		return err
	}

	return queries.IncrementUserKhatamCompleted(ctx, userUUID)
}

func parseUUID(raw string) (pgtype.UUID, error) {
	id, err := uuid.Parse(raw)
	if err != nil {
		return pgtype.UUID{}, err
	}
	return pgtype.UUID{Bytes: id, Valid: true}, nil
}

func formatUUID(val pgtype.UUID) string {
	if !val.Valid {
		return ""
	}
	return uuid.UUID(val.Bytes).String()
}

func (r *analyticsRepository) ListMilestoneCandidates(
	ctx context.Context,
	localDate time.Time,
) ([]entity.MilestoneCandidate, error) {
	rows, err := generated.New(r.db).ListNotificationMilestoneCandidates(ctx, pgtype.Date{
		Time:  timeutil.DateOnly(localDate),
		Valid: true,
	})
	if err != nil {
		return nil, err
	}

	candidates := make([]entity.MilestoneCandidate, 0, len(rows))

	for _, row := range rows {
		candidates = append(candidates, entity.MilestoneCandidate{
			UserID:          uuid.UUID(row.UserID.Bytes).String(),
			CurrentStreak:   int(row.CurrentStreak),
			LongestStreak:   int(row.LongestStreak),
			TotalPagesRead:  int(row.TotalPagesRead),
			PagesReadToday:  int(row.PagesToday),
			TotalKhatamDone: int(row.TotalKhatamCompleted),
			LastActiveDate:  row.LastActiveDate.Time,
		})
	}

	return candidates, nil
}

func (r *analyticsRepository) FindDailyTargetMinutes(ctx context.Context, userID string) (int, bool, error) {
	parsed, err := parseUUID(userID)
	if err != nil {
		return 0, false, err
	}

	value, err := generated.New(r.db).FindDailyTargetMinutesByUserID(ctx, parsed)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if !value.Valid {
		return 0, false, nil
	}

	return int(value.Int16), true, nil
}
