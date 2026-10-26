package usecase_test

import (
	"context"
	"testing"
	"time"

	analyticsentity "qurafy-services/internal/analytics/entity"
	recapentity "qurafy-services/internal/recap/entity"
	"qurafy-services/pkg/timeutil"
)

// TestWeeklyRecap_DayListsPersonalAndGroupSessionsSeparately locks the shape the
// app needs: one date can carry a personal session AND a group session, and they
// arrive as two distinct entries, never folded into one.
func TestWeeklyRecap_DayListsPersonalAndGroupSessionsSeparately(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	start := monday.Add(9 * time.Hour)
	personalStart := start
	personalEnd := start.Add(10 * time.Minute)
	groupStart := start.Add(2 * time.Hour)
	groupEnd := groupStart.Add(5 * time.Minute)

	personalSeconds := 600
	groupSeconds := 300

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: "personal", DurationSeconds: personalSeconds, PagesRead: 3},
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: groupSeconds, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{
			{
				Date: monday, PlanName: "Khatam Bareng", DayNumber: 1, TotalDays: 30,
				Sessions: []recapentity.RecapSession{
					{SessionID: "sess-personal", Scope: recapentity.RecapSessionScopePersonal,
						StartedAt: &personalStart, EndedAt: &personalEnd,
						Duration: durPtr(personalSeconds)},
					{SessionID: "sess-group", Scope: recapentity.RecapSessionScopeGroup,
						StartedAt: &groupStart, EndedAt: &groupEnd,
						Duration: durPtr(groupSeconds)},
				},
			},
		},
	}).GetWeeklyRecap(context.Background(), "user-two-scopes", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[0]
	if len(day.Sessions) != 2 {
		t.Fatalf("sessions = %d, want 2 (personal and group must not be merged)", len(day.Sessions))
	}

	// Every session must carry an explicit scope. An empty scope would let the
	// client silently mislabel a group session as personal, so check it directly
	// rather than only through the map below.
	for i, session := range day.Sessions {
		switch session.Scope {
		case recapentity.RecapSessionScopePersonal, recapentity.RecapSessionScopeGroup:
		default:
			t.Fatalf("sessions[%d].scope = %q, want %q or %q",
				i, session.Scope,
				recapentity.RecapSessionScopePersonal, recapentity.RecapSessionScopeGroup)
		}
		if session.SessionID == "" {
			t.Fatalf("sessions[%d].sessionId is empty", i)
		}
	}

	byScope := make(map[string]recapentity.RecapSession, 2)
	for _, session := range day.Sessions {
		if _, dup := byScope[session.Scope]; dup {
			t.Fatalf("two sessions share scope %q; scopes must distinguish them", session.Scope)
		}
		byScope[session.Scope] = session
	}

	personal, ok := byScope[recapentity.RecapSessionScopePersonal]
	if !ok {
		t.Fatalf("no personal session in %+v", day.Sessions)
	}
	group, ok := byScope[recapentity.RecapSessionScopeGroup]
	if !ok {
		t.Fatalf("no group session in %+v", day.Sessions)
	}

	if personal.SessionID != "sess-personal" {
		t.Errorf("personal sessionId = %q, want sess-personal", personal.SessionID)
	}
	if group.SessionID != "sess-group" {
		t.Errorf("group sessionId = %q, want sess-group", group.SessionID)
	}

	// Each entry keeps its OWN duration; neither is the day's combined total.
	if personal.Duration == nil || personal.Duration.Seconds != personalSeconds {
		t.Errorf("personal duration = %+v, want %ds", personal.Duration, personalSeconds)
	}
	if group.Duration == nil || group.Duration.Seconds != groupSeconds {
		t.Errorf("group duration = %+v, want %ds", group.Duration, groupSeconds)
	}

	// And the day's per-scope totals still agree with its sessions.
	if day.Duration.Seconds != personalSeconds {
		t.Errorf("day duration = %ds, want %ds", day.Duration.Seconds, personalSeconds)
	}
	if day.GroupDuration.Seconds != groupSeconds {
		t.Errorf("day groupDuration = %ds, want %ds", day.GroupDuration.Seconds, groupSeconds)
	}
}

// TestWeeklyRecap_GroupOnlyDayStillListsItsSession covers the reader who joined
// only a group that day: the day must still expose the group session, so the app
// can show what was read.
func TestWeeklyRecap_GroupOnlyDayStillListsItsSession(t *testing.T) {
	monday, _ := timeutil.ParseDate("2020-01-06")

	start := monday.Add(20 * time.Hour)
	end := start.Add(4 * time.Minute)
	groupSeconds := 240

	recap, err := newRecapService(&recapStatsRepo{
		stats: []recapentity.DailyStat{
			{Date: monday, Scope: recapentity.ScopeGroup, DurationSeconds: groupSeconds, PagesRead: 2},
		},
		schedules: []recapentity.RecapSchedule{
			{
				Date: monday, PlanName: "Khatam Bareng", DayNumber: 1, TotalDays: 30,
				Sessions: []recapentity.RecapSession{
					{SessionID: "sess-group-only", Scope: recapentity.RecapSessionScopeGroup,
						StartedAt: &start, EndedAt: &end, Duration: durPtr(groupSeconds)},
				},
			},
		},
	}).GetWeeklyRecap(context.Background(), "user-group-only", monday.Format(timeutil.DateFormat))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	day := recap.DailyBreakdown[0]
	if len(day.Sessions) != 1 {
		t.Fatalf("sessions = %d, want 1", len(day.Sessions))
	}
	if day.Sessions[0].Scope != recapentity.RecapSessionScopeGroup {
		t.Errorf("scope = %q, want group", day.Sessions[0].Scope)
	}
	if day.Duration.Seconds != 0 {
		t.Errorf("personal duration = %ds, want 0", day.Duration.Seconds)
	}
}

func durPtr(seconds int) *analyticsentity.Duration {
	d := analyticsentity.NewDuration(seconds)

	return &d
}
