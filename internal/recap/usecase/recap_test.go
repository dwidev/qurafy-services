package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	"qurafy-services/internal/recap/entity"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

type mockTierProvider struct {
	tier entitlement.Tier
}

func (m mockTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	return m.tier, nil
}

// countingTierProvider records how many times Tier was called, so a test can
// prove WeeklyRecapForPro skips the redundant tier read while GetWeeklyRecap
// still performs it.
type countingTierProvider struct {
	tier      entitlement.Tier
	tierCalls int
}

func (m *countingTierProvider) Tier(context.Context, string) (entitlement.Tier, error) {
	m.tierCalls++

	return m.tier, nil
}

type mockStatsReader struct {
	stats []entity.DailyStat
	err   error
}

func (m *mockStatsReader) FindDailyStatsRange(context.Context, string, time.Time, time.Time) ([]entity.DailyStat, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.stats, nil
}

type mockPauseReader struct {
	ranges entity.PauseRanges
	err    error
}

func (m *mockPauseReader) FindPauseRanges(context.Context, string) (entity.PauseRanges, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.ranges, nil
}

type mockScheduleReader struct {
	schedules []entity.RecapSchedule
	err       error
}

func (m *mockScheduleReader) FindSchedulesForRecap(context.Context, string, time.Time, time.Time) ([]entity.RecapSchedule, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.schedules, nil
}

func parseDate(val string) time.Time {
	t, _ := timeutil.ParseDate(val)
	return t
}

func TestGetWeeklyRecap_FreeTierRejected(t *testing.T) {
	svc := usecase.New(&mockStatsReader{})
	_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2026-09-28")
	if !errors.Is(err, apperror.ErrWeeklyRecapProRequired) {
		t.Fatalf("expected ErrWeeklyRecapProRequired, got %v", err)
	}
}

func TestGetWeeklyRecap_ValidationErrors(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	t.Run("empty user id", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "", "2026-09-28")
		if !errors.Is(err, apperror.ErrUnauthorized) {
			t.Fatalf("expected unauthorized, got %v", err)
		}
	})

	t.Run("invalid date format", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "not-a-date")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST, got %v", err)
		}
	})

	t.Run("non-Monday rejected", func(t *testing.T) {
		// 2026-09-29 is a Tuesday.
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2026-09-29")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST for Tuesday, got %v", err)
		}
	})

	t.Run("future weekStart rejected", func(t *testing.T) {
		_, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2099-01-05")
		if err == nil || apperror.As(err).Code != apperror.ErrInvalidRequest.Code {
			t.Fatalf("expected INVALID_REQUEST for future date, got %v", err)
		}
	})
}

func TestGetWeeklyRecap_EmptyWeek(t *testing.T) {
	svc := usecase.New(&mockStatsReader{stats: nil}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.IsEmpty {
		t.Errorf("expected IsEmpty=true, got false")
	}
	if res.ActiveDays != 0 || res.TotalPagesRead != 0 || res.TotalReading != (analyticsentity.Duration{}) {
		t.Errorf("expected zero metrics, got %+v", res)
	}
	if len(res.DailyBreakdown) != 7 {
		t.Fatalf("expected exactly 7 breakdown items, got %d", len(res.DailyBreakdown))
	}
	// All past days without reading are marked missed.
	if res.MissedDays != 7 {
		t.Errorf("expected 7 missed days, got %d", res.MissedDays)
	}
	for _, day := range res.DailyBreakdown {
		if day.Status != "missed" {
			t.Errorf("expected status 'missed', got %q for date %s", day.Status, day.Date)
		}
	}
}

// TestWeeklyRecapForPro_SkipsTierRead guards the Mitigasi 2 change: the fan-out
// path already gated the reader on tier, so WeeklyRecapForPro must not read the
// tier again. GetWeeklyRecap, by contrast, is the HTTP entry point and must keep
// its tier check.
func TestWeeklyRecapForPro_SkipsTierRead(t *testing.T) {
	t.Run("WeeklyRecapForPro does not read tier", func(t *testing.T) {
		tiers := &countingTierProvider{tier: entitlement.TierPro}
		svc := usecase.New(&mockStatsReader{}).WithTierProvider(tiers)

		if _, err := svc.WeeklyRecapForPro(context.Background(), "user-1", "2020-01-06"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if tiers.tierCalls != 0 {
			t.Errorf("expected WeeklyRecapForPro to skip the tier read, got %d calls", tiers.tierCalls)
		}
	})

	t.Run("GetWeeklyRecap still reads tier", func(t *testing.T) {
		tiers := &countingTierProvider{tier: entitlement.TierPro}
		svc := usecase.New(&mockStatsReader{}).WithTierProvider(tiers)

		if _, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06"); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if tiers.tierCalls != 1 {
			t.Errorf("expected GetWeeklyRecap to read tier once, got %d calls", tiers.tierCalls)
		}
	})

	t.Run("WeeklyRecapForPro still rejects an empty user", func(t *testing.T) {
		svc := usecase.New(&mockStatsReader{}).WithTierProvider(&countingTierProvider{tier: entitlement.TierPro})

		_, err := svc.WeeklyRecapForPro(context.Background(), "", "2020-01-06")
		if err == nil || apperror.As(err).Code != apperror.ErrUnauthorized.Code {
			t.Fatalf("expected ErrUnauthorized, got %v", err)
		}
	})
}

func TestGetWeeklyRecap_MixedWeekWithPauseAndReading(t *testing.T) {
	// Past week: Monday 2020-01-06 to Sunday 2020-01-12.
	// Mon: read 5 pages, 600s, target met
	// Tue: paused
	// Wed: paused
	// Thu: missed (no read, not paused)
	// Fri: read 10 pages, 1200s, target met
	// Sat: read 2 pages, 180s, target NOT met
	// Sun: missed
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
		{Date: parseDate("2020-01-10"), DurationSeconds: 1200, PagesRead: 10, IsTargetMet: true},
		{Date: parseDate("2020-01-11"), DurationSeconds: 180, PagesRead: 2, IsTargetMet: false},
	}
	pauseRanges := entity.PauseRanges{
		{
			StartDate: parseDate("2020-01-07"),
			EndDate:   parseDate("2020-01-08"),
		},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithPauseRangeReader(&mockPauseReader{ranges: pauseRanges})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.IsEmpty {
		t.Errorf("expected IsEmpty=false")
	}
	if res.ActiveDays != 3 {
		t.Errorf("expected 3 active days, got %d", res.ActiveDays)
	}
	if res.TargetMetDays != 2 {
		t.Errorf("expected 2 target-met days, got %d", res.TargetMetDays)
	}
	if res.PausedDays != 2 {
		t.Errorf("expected 2 paused days, got %d", res.PausedDays)
	}
	// Missed: Thu, Sun = 2 days.
	if res.MissedDays != 2 {
		t.Errorf("expected 2 missed days, got %d", res.MissedDays)
	}
	if res.TotalPagesRead != 17 {
		t.Errorf("expected 17 total pages, got %d", res.TotalPagesRead)
	}
	// Total seconds: 600 + 1200 + 180 = 1980s => 33 minutes => 0.6 hours.
	if res.TotalReading.Seconds != 1980 {
		t.Errorf("expected 1980 total seconds, got %d", res.TotalReading.Seconds)
	}
	if res.TotalReading.Minutes != 33 {
		t.Errorf("expected 33 minutes, got %d", res.TotalReading.Minutes)
	}
	if res.TotalReading.Hours != 0.6 {
		t.Errorf("expected 0.6 hours, got %v", res.TotalReading.Hours)
	}

	// Verify day-by-day status:
	expectedStatuses := []string{
		"completed", // Mon
		"paused",    // Tue
		"paused",    // Wed
		"missed",    // Thu
		"completed", // Fri
		"completed", // Sat
		"missed",    // Sun
	}
	for i, expected := range expectedStatuses {
		actual := res.DailyBreakdown[i].Status
		if actual != expected {
			t.Errorf("day %d (%s): expected status %q, got %q", i, res.DailyBreakdown[i].Date, expected, actual)
		}
	}
}

func TestGetWeeklyRecap_MR21NoPrivateFieldsInJSON(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})
	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}
	jsonStr := string(marshaled)

	// Still-disallowed private data per MR-21 and BR-RECAP. Reflection is no
	// longer banned: it now flows through as client-encrypted ciphertext (see
	// TestGetWeeklyRecap_ReflectionCiphertextPassthrough), which the backend
	// cannot read.
	disallowed := []string{
		"pauseReason",
		"reasonCode",
		"timeDistribution",
		"subuh",
		"maghrib",
	}
	for _, term := range disallowed {
		if containsSubstring(jsonStr, term) {
			t.Errorf("MR-21 violation: JSON payload leaked private field %q: %s", term, jsonStr)
		}
	}
}

func TestGetWeeklyRecap_EnrichesDaysWithPlanSurahAndReflection(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
		{Date: parseDate("2020-01-10"), DurationSeconds: 1200, PagesRead: 10, IsTargetMet: true},
	}
	iv := "test-iv"
	schedules := []entity.RecapSchedule{
		{
			Date:      parseDate("2020-01-06"),
			DayNumber: 1,
			PlanName:  "Khatam Ramadhan",
			// The surah identity now travels inside the position, so the fixture
			// places it there — exactly where a client reads it from.
			StartPosition: &entity.RecapPosition{
				Surah: 5, Verse: 1,
				SurahNameID: "Al-Ma'idah", SurahNameArabic: "المائدة",
			},
			Reflection: &entity.ReflectionPayload{
				FeelingEmoji:     "🤲",
				FeelingLabel:     "Tenang & Bersyukur",
				EncryptedContent: "ciphertext-base64",
				EncryptionIv:     &iv,
			},
		},
		{
			Date:      parseDate("2020-01-10"),
			DayNumber: 5,
			PlanName:  "Khatam Ramadhan",
			StartPosition: &entity.RecapPosition{
				Surah: 6, Verse: 1,
				SurahNameID: "Al-An'am", SurahNameArabic: "الأنعام",
			},
		},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	monday := res.DailyBreakdown[0]
	// Plan identity moved into the day's schedule entry, so a day with a group
	// share can describe each schedule instead of borrowing the plan's title.
	if len(monday.Schedules) != 1 {
		t.Fatalf("expected 1 schedule on Monday, got %d", len(monday.Schedules))
	}
	entry := monday.Schedules[0]
	if entry.PlanName != "Khatam Ramadhan" {
		t.Errorf("expected planName on Monday schedule, got %q", entry.PlanName)
	}
	// The surah identity lives in the entry's position, not beside it, so the
	// name a client shows comes from the same object as the range.
	if entry.StartPosition == nil || entry.StartPosition.SurahNameID != "Al-Ma'idah" {
		t.Errorf("expected startPosition surahNameId 'Al-Ma'idah', got %+v", entry.StartPosition)
	}
	if entry.StartPosition.SurahNameArabic != "المائدة" {
		t.Errorf("expected startPosition surahNameArabic 'المائدة', got %q", entry.StartPosition.SurahNameArabic)
	}
	// The reflection hangs off the personal schedule, because that is the row it
	// is stored against.
	if entry.Reflection == nil || entry.Reflection.EncryptedContent != "ciphertext-base64" {
		t.Fatalf("expected reflection ciphertext on the personal schedule, got %+v", entry.Reflection)
	}
	if entry.Reflection.EncryptionIv == nil || *entry.Reflection.EncryptionIv != "test-iv" {
		t.Errorf("expected encryptionIv passthrough, got %+v", entry.Reflection.EncryptionIv)
	}
	// The mood is plaintext by design and travels alongside the ciphertext.
	if entry.Reflection.FeelingEmoji != "🤲" {
		t.Errorf("expected feelingEmoji '🤲', got %q", entry.Reflection.FeelingEmoji)
	}
	if entry.Reflection.FeelingLabel != "Tenang & Bersyukur" {
		t.Errorf("expected feelingLabel 'Tenang & Bersyukur', got %q", entry.Reflection.FeelingLabel)
	}

	friday := res.DailyBreakdown[4]
	if len(friday.Schedules) != 1 ||
		friday.Schedules[0].StartPosition == nil ||
		friday.Schedules[0].StartPosition.SurahNameID != "Al-An'am" {
		t.Errorf("expected Friday position surahNameId 'Al-An'am', got %+v", friday.Schedules)
	}
	for _, schedule := range friday.Schedules {
		if schedule.Reflection != nil {
			t.Errorf("expected no reflection on Friday, got %+v", schedule.Reflection)
		}
	}

	// A day without a schedule stays bare (omitempty).
	tuesday := res.DailyBreakdown[1]
	if len(tuesday.Schedules) != 0 {
		t.Errorf("expected Tuesday to have no schedules, got %+v", tuesday)
	}
}

func intPtr(v int) *int { return &v }

func TestGetWeeklyRecap_IncludesPositionsAndSessions(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 900, PagesRead: 8, IsTargetMet: true},
	}
	startedAt := parseDate("2020-01-06")
	schedules := []entity.RecapSchedule{
		{
			Date:      parseDate("2020-01-06"),
			DayNumber: 1,
			PlanName:  "Khatam Ramadhan",
			StartPosition: &entity.RecapPosition{
				Page: 1, Surah: 1, Verse: 1, Juz: 1,
				SurahNameID: "Al-Fatihah", SurahNameArabic: "الفاتحة",
			},
			EndPosition: &entity.RecapPosition{
				Page: 2, Surah: 2, Verse: 5, Juz: 1,
				SurahNameID: "Al-Baqarah", SurahNameArabic: "البقرة",
			},
			Sessions: []entity.RecapSession{
				{
					StartPosition: &entity.RecapPosition{Page: 1, Surah: 1},
					EndPosition:   &entity.RecapPosition{Page: 1, Surah: 1},
					Duration:      durationPtr(300),
					StartedAt:     &startedAt,
				},
				{
					StartPosition: &entity.RecapPosition{Page: 2, Surah: 2},
					EndPosition:   &entity.RecapPosition{Page: 2, Surah: 2},
					Duration:      durationPtr(600),
					StartedAt:     &startedAt,
				},
			},
		},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Positions and sessions now live on the schedule entry, so a day carrying
	// both a personal plan day and a group share can describe each one.
	monday := res.DailyBreakdown[0]
	if len(monday.Schedules) != 1 {
		t.Fatalf("expected 1 schedule on Monday, got %d", len(monday.Schedules))
	}
	entry := monday.Schedules[0]
	if entry.StartPosition == nil || entry.StartPosition.SurahNameID != "Al-Fatihah" {
		t.Fatalf("expected startPosition with surahNameId, got %+v", entry.StartPosition)
	}
	if entry.StartPosition.SurahNameArabic != "الفاتحة" {
		t.Errorf("expected startPosition surahNameArabic, got %q", entry.StartPosition.SurahNameArabic)
	}
	if entry.EndPosition == nil || entry.EndPosition.SurahNameID != "Al-Baqarah" {
		t.Fatalf("expected endPosition with surahNameId, got %+v", entry.EndPosition)
	}
	if len(entry.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(entry.Sessions))
	}
	if entry.Sessions[0].Duration == nil || entry.Sessions[0].Duration.Seconds != 300 {
		t.Errorf("expected first session 300s, got %+v", entry.Sessions[0].Duration)
	}
	if entry.Sessions[1].StartedAt == nil {
		t.Errorf("expected second session startedAt, got nil")
	}

	// A day without a schedule omits schedules entirely.
	tuesday := res.DailyBreakdown[1]
	if len(tuesday.Schedules) != 0 {
		t.Errorf("expected bare day without schedules, got %+v", tuesday)
	}
}

func TestGetWeeklyRecap_PositionsOmittedInJSONWhenAbsent(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})
	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(marshaled, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	days := payload["dailyBreakdown"].([]any)
	day0 := days[0].(map[string]any)
	for _, key := range []string{"startPosition", "endPosition", "sessions"} {
		if _, present := day0[key]; present {
			t.Errorf("expected %q to be omitted for a bare day, got %v", key, day0[key])
		}
	}
}

func TestGetWeeklyRecap_ReflectionCiphertextPassthrough(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
	}
	schedules := []entity.RecapSchedule{
		{
			Date:      parseDate("2020-01-06"),
			DayNumber: 1,
			PlanName:  "Khatam Ramadhan",
			StartPosition: &entity.RecapPosition{
				Surah: 1, Verse: 1,
				SurahNameID: "Al-Fatihah", SurahNameArabic: "الفاتحة",
			},
			Reflection: &entity.ReflectionPayload{EncryptedContent: "U2FsdGVkX1+abc=="},
		},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(marshaled, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	days := payload["dailyBreakdown"].([]any)
	day0 := days[0].(map[string]any)

	// The reflection travels inside the personal schedule entry, not on the day.
	if _, onDay := day0["reflection"]; onDay {
		t.Error("reflection must not sit at day level; it belongs to the personal schedule")
	}
	rawSchedules, hasSchedules := day0["schedules"].([]any)
	if !hasSchedules || len(rawSchedules) == 0 {
		t.Fatalf("expected schedules on the day, got %T", day0["schedules"])
	}
	entry0 := rawSchedules[0].(map[string]any)

	reflection, ok := entry0["reflection"].(map[string]any)
	if !ok {
		t.Fatalf("expected reflection object on the schedule entry, got %T", entry0["reflection"])
	}
	if reflection["encryptedContent"] != "U2FsdGVkX1+abc==" {
		t.Errorf("expected ciphertext passed through verbatim, got %v", reflection["encryptedContent"])
	}
	if _, hasIv := reflection["encryptionIv"]; hasIv {
		t.Errorf("expected encryptionIv omitted when absent, got %v", reflection["encryptionIv"])
	}
}

func TestGetWeeklyRecap_LowestDayNumberWinsOnDateCollision(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
	}
	schedules := []entity.RecapSchedule{
		{Date: parseDate("2020-01-06"), DayNumber: 9, PlanName: "Later Plan",
			StartPosition: &entity.RecapPosition{Surah: 114, Verse: 1, SurahNameID: "An-Nas"}},
		{Date: parseDate("2020-01-06"), DayNumber: 2, PlanName: "Earlier Plan",
			StartPosition: &entity.RecapPosition{Surah: 1, Verse: 1, SurahNameID: "Al-Fatihah"}},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	first := res.DailyBreakdown[0].Schedules
	if len(first) != 1 {
		t.Fatalf("expected 1 schedule, got %d", len(first))
	}
	if first[0].PlanName != "Earlier Plan" {
		t.Errorf("expected lowest day number to win, got %q", first[0].PlanName)
	}
	if first[0].StartPosition == nil || first[0].StartPosition.SurahNameID != "Al-Fatihah" {
		t.Errorf("expected surah from lowest day number, got %+v", first[0].StartPosition)
	}
}

func TestGetWeeklyRecap_PicksDominantPlanForTheWeek(t *testing.T) {
	// Mon-Thu belong to "Khatam Ramadhan", Fri belongs to "Khatam Syawal": the
	// week is titled by the plan that covered the most days.
	schedules := []entity.RecapSchedule{
		{Date: parseDate("2020-01-06"), DayNumber: 1, TotalDays: 30, PlanName: "Khatam Ramadhan", PlanOrder: 100},
		{Date: parseDate("2020-01-07"), DayNumber: 2, TotalDays: 30, PlanName: "Khatam Ramadhan", PlanOrder: 100},
		{Date: parseDate("2020-01-08"), DayNumber: 3, TotalDays: 30, PlanName: "Khatam Ramadhan", PlanOrder: 100},
		{Date: parseDate("2020-01-09"), DayNumber: 4, TotalDays: 30, PlanName: "Khatam Ramadhan", PlanOrder: 100},
		{Date: parseDate("2020-01-10"), DayNumber: 1, TotalDays: 30, PlanName: "Khatam Syawal", PlanOrder: 200},
	}

	svc := usecase.New(&mockStatsReader{}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.PlanName != "Khatam Ramadhan" {
		t.Errorf("expected week planName 'Khatam Ramadhan', got %q", res.PlanName)
	}

	// Per-day plan name, day number, and total days describe the day's schedule.
	monday := res.DailyBreakdown[0].Schedules
	if len(monday) != 1 || monday[0].PlanName != "Khatam Ramadhan" ||
		monday[0].DayNumber != 1 || monday[0].TotalDays != 30 {
		t.Errorf("unexpected Monday plan fields: %+v", monday)
	}

	friday := res.DailyBreakdown[4].Schedules
	if len(friday) != 1 || friday[0].PlanName != "Khatam Syawal" ||
		friday[0].DayNumber != 1 || friday[0].TotalDays != 30 {
		t.Errorf("unexpected Friday plan fields: %+v", friday)
	}

	// A day with a schedule carries its plan fields.
	wednesday := res.DailyBreakdown[2].Schedules
	if len(wednesday) != 1 || wednesday[0].PlanName == "" || wednesday[0].DayNumber == 0 {
		t.Errorf("expected Wednesday plan fields, got %+v", wednesday)
	}
}

func TestGetWeeklyRecap_DominantPlanTieGoesToOlderPlan(t *testing.T) {
	// Each plan covers one day, so the older plan (lower plan order) names the week.
	schedules := []entity.RecapSchedule{
		{Date: parseDate("2020-01-06"), DayNumber: 10, PlanName: "Newer Plan", PlanOrder: 500},
		{Date: parseDate("2020-01-07"), DayNumber: 99, PlanName: "Older Plan", PlanOrder: 100},
	}

	svc := usecase.New(&mockStatsReader{}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.PlanName != "Older Plan" {
		t.Errorf("expected the older plan to win the tie, got %q", res.PlanName)
	}
}

func TestGetWeeklyRecap_WeekPlanNameOmittedWithoutSchedules(t *testing.T) {
	svc := usecase.New(&mockStatsReader{}).WithTierProvider(mockTierProvider{tier: entitlement.TierPro})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.PlanName != "" {
		t.Errorf("expected empty week planName, got %q", res.PlanName)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(marshaled, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	if _, present := payload["planName"]; present {
		t.Errorf("expected week-level planName omitted when no plan covers the week, got %v", payload["planName"])
	}
}

func TestGetWeeklyRecap_PlanFieldsOmittedOnBareDay(t *testing.T) {
	schedules := []entity.RecapSchedule{
		{Date: parseDate("2020-01-06"), DayNumber: 1, TotalDays: 30, PlanName: "Khatam Ramadhan", PlanOrder: 100},
	}

	svc := usecase.New(&mockStatsReader{}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	marshaled, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("marshal error: %v", err)
	}

	var payload map[string]any
	if err := json.Unmarshal(marshaled, &payload); err != nil {
		t.Fatalf("unmarshal error: %v", err)
	}

	days := payload["dailyBreakdown"].([]any)
	tuesday := days[1].(map[string]any)
	for _, key := range []string{"planName", "dayNumber", "totalDays"} {
		if _, present := tuesday[key]; present {
			t.Errorf("expected %q omitted for a schedule-less day, got %v", key, tuesday[key])
		}
	}
}

func TestGetWeeklyRecap_ScheduleReaderErrorIsReturned(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{err: errors.New("boom")})

	if _, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06"); err == nil {
		t.Fatal("expected the schedule read error to surface, got nil")
	}
}

func containsSubstring(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
