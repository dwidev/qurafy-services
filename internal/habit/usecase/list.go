package usecase

import (
	"context"
	"sort"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

type ListHabitsInput struct {
	UserID   string
	Status   string
	From     *time.Time
	To       *time.Time
	Timezone string
	Today    time.Time // optional override (tests); normally resolved from timezone
}

type ListPrayersInput struct {
	UserID   string
	Date     *time.Time
	Timezone string
	Today    time.Time // optional override (tests)
}

// Dashboard returns today's prayer checklist plus the user's habits with their
// entries and streak. Streak/doneToday are aggregated in SQL; only entries in
// the requested [from, to] window are read, bounded by a LIMIT.
func (s *Service) Dashboard(ctx context.Context, input ListHabitsInput) (entity.Dashboard, error) {
	if strings.TrimSpace(input.UserID) == "" {
		return entity.Dashboard{}, apperror.ErrUnauthorized
	}

	status := entity.Status(strings.TrimSpace(input.Status))
	if status == "" {
		status = entity.StatusActive
	}
	if !status.IsValid() {
		return entity.Dashboard{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be active or archived")
	}

	today := s.resolveToday(ctx, input.UserID, input.Timezone, input.Today)
	// Default window starts on the first day of the previous month.
	firstOfThisMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
	from := firstOfThisMonth.AddDate(0, -1, 0)
	if input.From != nil {
		from = *input.From
	}
	to := today
	if input.To != nil {
		to = *input.To
	}
	if from.After(to) {
		return entity.Dashboard{}, apperror.WithMessage(apperror.ErrInvalidRequest, "from must not be after to")
	}

	days := int(to.Sub(from).Hours()/24) + 1
	if days < 1 || days > maxDashboardRangeDays {
		return entity.Dashboard{}, apperror.WithMessage(apperror.ErrInvalidRequest, "range must not exceed 366 days")
	}

	prayers, err := s.prayerChecklist(ctx, input.UserID, today)
	if err != nil {
		return entity.Dashboard{}, err
	}

	habits, err := s.repo.ListHabits(ctx, input.UserID, status)
	if err != nil {
		return entity.Dashboard{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	streaks, err := s.repo.ListHabitStreaks(ctx, input.UserID, status, today)
	if err != nil {
		return entity.Dashboard{}, apperror.Wrap(apperror.ErrInternal, err)
	}

	hasDerived := false
	for _, habit := range habits {
		if habit.Source == entity.SourceDerivedTilawah {
			hasDerived = true
			break
		}
	}

	var reading entity.Streak
	if hasDerived {
		reading, err = s.repo.ReadingStreak(ctx, input.UserID, today)
		if err != nil {
			return entity.Dashboard{}, apperror.Wrap(apperror.ErrInternal, err)
		}
	}

	var entries []entity.Entry
	if len(habits) > 0 {
		// One row at most per (habit, date), so this bound returns every display
		// entry for the window without paging the response itself.
		entries, err = s.repo.ListEntriesForUser(ctx, input.UserID, status, from, to, days*len(habits), 0)
		if err != nil {
			return entity.Dashboard{}, apperror.Wrap(apperror.ErrInternal, err)
		}
	}

	entriesByHabit := make(map[string][]entity.Entry)
	for _, entry := range entries {
		entriesByHabit[entry.HabitID] = append(entriesByHabit[entry.HabitID], entry)
	}

	var activitySet map[string]bool
	if hasDerived {
		activityDates, activityErr := s.repo.ListReadingActivityDates(ctx, input.UserID, from, to, days, 0)
		if activityErr != nil {
			return entity.Dashboard{}, apperror.Wrap(apperror.ErrInternal, activityErr)
		}

		activitySet = make(map[string]bool, len(activityDates))
		for _, date := range activityDates {
			activitySet[date.Format(timeutil.DateFormat)] = true
		}
	}

	views := make([]entity.HabitView, 0, len(habits))
	for _, habit := range habits {
		if habit.Source == entity.SourceDerivedTilawah {
			views = append(views, buildDerivedView(habit, activitySet, reading, from, to, today))
			continue
		}

		views = append(views, buildManualView(habit, entriesByHabit[habit.ID], streaks[habit.ID], from, to, today))
	}

	return entity.Dashboard{Prayers: prayers, Habits: views}, nil
}

// buildManualView assembles a user-created habit from its stored entries.
func buildManualView(habit entity.Habit, entries []entity.Entry, streak entity.Streak, from, to, today time.Time) entity.HabitView {
	view := baseView(habit, streak, today)

	for _, entry := range entries {
		if !withinRange(entry.Date, from, to) {
			continue
		}

		view.Entries = append(view.Entries, entity.EntryView{
			Date:  entry.Date.Format(timeutil.DateFormat),
			Value: entry.Value,
		})
	}

	return view
}

// buildDerivedView synthesises entries for a derived-tilawah habit from the
// user's reading activity dates.
func buildDerivedView(habit entity.Habit, activitySet map[string]bool, streak entity.Streak, from, to, today time.Time) entity.HabitView {
	view := baseView(habit, streak, today)

	dates := make([]string, 0, len(activitySet))
	for date := range activitySet {
		parsed, err := time.Parse(timeutil.DateFormat, date)
		if err != nil {
			continue
		}
		if withinRange(parsed, from, to) && !parsed.Before(habit.StartDate) {
			dates = append(dates, date)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(dates)))

	for _, date := range dates {
		view.Entries = append(view.Entries, entity.EntryView{Date: date, Value: 1})
	}

	return view
}

func baseView(habit entity.Habit, streak entity.Streak, today time.Time) entity.HabitView {
	var reminderTime *string
	if habit.ReminderTime != "" {
		value := habit.ReminderTime
		reminderTime = &value
	}

	status := habit.Status
	upcoming := habit.Status == entity.StatusActive && habit.StartDate.After(today)
	if upcoming {
		status = entity.StatusUpcoming
		streak = entity.Streak{}
	}

	return entity.HabitView{
		ID:              habit.ID,
		Title:           habit.Title,
		IconKey:         habit.IconKey,
		Category:        habit.Category,
		Mode:            habit.Mode,
		ScheduleLabel:   habit.ScheduleLabel,
		Target:          habit.Target,
		TargetUnit:      habit.TargetUnit,
		IsPinned:        habit.IsPinned,
		Source:          habit.Source,
		Status:          status,
		StartDate:       habit.StartDate.Format(timeutil.DateFormat),
		ReminderEnabled: habit.ReminderEnabled,
		ReminderTime:    reminderTime,
		Streak:          streak.Count,
		DoneToday:       streak.DoneToday,
		Entries:         []entity.EntryView{},
	}
}
