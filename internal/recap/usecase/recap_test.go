package usecase_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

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
	if res.ActiveDays != 0 || res.TotalPagesRead != 0 || res.TotalDurationMinutes != 0 {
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
	// Total seconds: 600 + 1200 + 180 = 1980s => 33 minutes.
	if res.TotalDurationMinutes != 33 {
		t.Errorf("expected 33 minutes, got %d", res.TotalDurationMinutes)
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
			Date:            parseDate("2020-01-06"),
			DayNumber:       1,
			PlanName:        "Khatam Ramadhan",
			SurahNameID:     "Al-Ma'idah",
			SurahNameArabic: "المائدة",
			Reflection: &entity.ReflectionPayload{
				FeelingEmoji:     "🤲",
				FeelingLabel:     "Tenang & Bersyukur",
				EncryptedContent: "ciphertext-base64",
				EncryptionIv:     &iv,
			},
		},
		{
			Date:            parseDate("2020-01-10"),
			DayNumber:       5,
			PlanName:        "Khatam Ramadhan",
			SurahNameID:     "Al-An'am",
			SurahNameArabic: "الأنعام",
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
	if monday.PlanName != "Khatam Ramadhan" {
		t.Errorf("expected planName on Monday, got %q", monday.PlanName)
	}
	if monday.SurahNameID != "Al-Ma'idah" {
		t.Errorf("expected surahNameId 'Al-Ma'idah', got %q", monday.SurahNameID)
	}
	if monday.SurahNameArabic != "المائدة" {
		t.Errorf("expected surahNameArabic 'المائدة', got %q", monday.SurahNameArabic)
	}
	if monday.Reflection == nil || monday.Reflection.EncryptedContent != "ciphertext-base64" {
		t.Fatalf("expected reflection ciphertext passed through, got %+v", monday.Reflection)
	}
	if monday.Reflection.EncryptionIv == nil || *monday.Reflection.EncryptionIv != "test-iv" {
		t.Errorf("expected encryptionIv passthrough, got %+v", monday.Reflection.EncryptionIv)
	}
	// The mood is plaintext by design and travels alongside the ciphertext.
	if monday.Reflection.FeelingEmoji != "🤲" {
		t.Errorf("expected feelingEmoji '🤲', got %q", monday.Reflection.FeelingEmoji)
	}
	if monday.Reflection.FeelingLabel != "Tenang & Bersyukur" {
		t.Errorf("expected feelingLabel 'Tenang & Bersyukur', got %q", monday.Reflection.FeelingLabel)
	}

	friday := res.DailyBreakdown[4]
	if friday.SurahNameID != "Al-An'am" {
		t.Errorf("expected Friday surahNameId 'Al-An'am', got %q", friday.SurahNameID)
	}
	if friday.Reflection != nil {
		t.Errorf("expected no reflection on Friday, got %+v", friday.Reflection)
	}

	// A day without a schedule stays bare (omitempty).
	tuesday := res.DailyBreakdown[1]
	if tuesday.PlanName != "" || tuesday.SurahNameID != "" || tuesday.Reflection != nil {
		t.Errorf("expected Tuesday to have no plan/surah/reflection, got %+v", tuesday)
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
			Date:            parseDate("2020-01-06"),
			DayNumber:       1,
			PlanName:        "Khatam Ramadhan",
			SurahNameID:     "Al-Fatihah",
			SurahNameArabic: "الفاتحة",
			StartPosition: &entity.RecapPosition{
				Page: intPtr(1), Surah: intPtr(1), Verse: intPtr(1), Juz: intPtr(1),
				SurahName: "Al-Fatihah", SurahNameAr: "الفاتحة",
			},
			EndPosition: &entity.RecapPosition{
				Page: intPtr(2), Surah: intPtr(2), Verse: intPtr(5), Juz: intPtr(1),
				SurahName: "Al-Baqarah", SurahNameAr: "البقرة",
			},
			Sessions: []entity.RecapSession{
				{
					StartPosition:   &entity.RecapPosition{Page: intPtr(1), Surah: intPtr(1)},
					EndPosition:     &entity.RecapPosition{Page: intPtr(1), Surah: intPtr(1)},
					DurationSeconds: intPtr(300),
					StartedAt:       &startedAt,
				},
				{
					StartPosition:   &entity.RecapPosition{Page: intPtr(2), Surah: intPtr(2)},
					EndPosition:     &entity.RecapPosition{Page: intPtr(2), Surah: intPtr(2)},
					DurationSeconds: intPtr(600),
					StartedAt:       &startedAt,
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

	monday := res.DailyBreakdown[0]
	if monday.StartPosition == nil || monday.StartPosition.SurahName != "Al-Fatihah" {
		t.Fatalf("expected startPosition with surahName, got %+v", monday.StartPosition)
	}
	if monday.StartPosition.SurahNameAr != "الفاتحة" {
		t.Errorf("expected startPosition surahNameAr, got %q", monday.StartPosition.SurahNameAr)
	}
	if monday.EndPosition == nil || monday.EndPosition.SurahName != "Al-Baqarah" {
		t.Fatalf("expected endPosition with surahName, got %+v", monday.EndPosition)
	}
	if len(monday.Sessions) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(monday.Sessions))
	}
	if monday.Sessions[0].DurationSeconds == nil || *monday.Sessions[0].DurationSeconds != 300 {
		t.Errorf("expected first session 300s, got %+v", monday.Sessions[0].DurationSeconds)
	}
	if monday.Sessions[1].StartedAt == nil {
		t.Errorf("expected second session startedAt, got nil")
	}

	// A day without sessions omits positions and sessions entirely.
	tuesday := res.DailyBreakdown[1]
	if tuesday.StartPosition != nil || tuesday.EndPosition != nil || tuesday.Sessions != nil {
		t.Errorf("expected bare day without sessions, got %+v", tuesday)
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
			Date:            parseDate("2020-01-06"),
			DayNumber:       1,
			PlanName:        "Khatam Ramadhan",
			SurahNameID:     "Al-Fatihah",
			SurahNameArabic: "الفاتحة",
			Reflection:      &entity.ReflectionPayload{EncryptedContent: "U2FsdGVkX1+abc=="},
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

	reflection, ok := day0["reflection"].(map[string]any)
	if !ok {
		t.Fatalf("expected reflection object, got %T", day0["reflection"])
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
		{Date: parseDate("2020-01-06"), DayNumber: 9, PlanName: "Later Plan", SurahNameID: "An-Nas"},
		{Date: parseDate("2020-01-06"), DayNumber: 2, PlanName: "Earlier Plan", SurahNameID: "Al-Fatihah"},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{schedules: schedules})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if res.DailyBreakdown[0].PlanName != "Earlier Plan" {
		t.Errorf("expected lowest day number to win, got %q", res.DailyBreakdown[0].PlanName)
	}
	if res.DailyBreakdown[0].SurahNameID != "Al-Fatihah" {
		t.Errorf("expected surah from lowest day number, got %q", res.DailyBreakdown[0].SurahNameID)
	}
}

func TestGetWeeklyRecap_ScheduleReaderErrorDegradesGracefully(t *testing.T) {
	stats := []entity.DailyStat{
		{Date: parseDate("2020-01-06"), DurationSeconds: 600, PagesRead: 5, IsTargetMet: true},
	}

	svc := usecase.New(&mockStatsReader{stats: stats}).
		WithTierProvider(mockTierProvider{tier: entitlement.TierPro}).
		WithScheduleReader(&mockScheduleReader{err: errors.New("boom")})

	res, err := svc.GetWeeklyRecap(context.Background(), "user-1", "2020-01-06")
	if err != nil {
		t.Fatalf("expected enrichment error to be swallowed, got %v", err)
	}
	if res.ActiveDays != 1 {
		t.Errorf("expected recap metrics intact, got ActiveDays=%d", res.ActiveDays)
	}
	if res.DailyBreakdown[0].PlanName != "" {
		t.Errorf("expected no plan name on degraded read, got %q", res.DailyBreakdown[0].PlanName)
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
