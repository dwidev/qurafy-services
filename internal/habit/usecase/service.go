package usecase

import (
	"context"
	"strings"
	"time"

	"qurafy-services/internal/habit/entity"
	"qurafy-services/internal/habit/repository"
	"qurafy-services/pkg/timeutil"
)

// TimezoneReader resolves a user's stored IANA timezone. It is satisfied by the
// user domain's timezone repository, wired in the container so this domain does
// not import another domain.
type TimezoneReader interface {
	GetTimezone(ctx context.Context, userID string) (string, error)
}

// Service holds the habit business rules. It talks only to the repository
// contract; no HTTP or pgx import lives here.
type Service struct {
	repo      repository.Repository
	timezones TimezoneReader
}

func New(repo repository.Repository, timezones TimezoneReader) *Service {
	return &Service{repo: repo, timezones: timezones}
}

// maxDashboardRangeDays bounds GET /habits so a single call cannot ask for an
// unbounded history. Longer ranges go through the paginated per-habit endpoint.
const maxDashboardRangeDays = 366

// entryDone reports whether a stored value counts as done for a habit. The same
// rule is encoded in the aggregate streak queries, so both stay in sync.
func entryDone(habit entity.Habit, value int) bool {
	if value <= 0 {
		return false
	}

	if habit.Mode != entity.ModeIncrement {
		return true
	}

	if habit.Target == nil {
		return true
	}

	return value >= *habit.Target
}

// withinRange reports whether date is in [from, to] by day.
func withinRange(date, from, to time.Time) bool {
	return !date.Before(from) && !date.After(to)
}

// resolveToday returns the user's local date. An explicit override (tests) wins;
// otherwise X-Timezone, then the user's stored timezone, then Asia/Jakarta.
func (s *Service) resolveToday(ctx context.Context, userID, headerTimezone string, override time.Time) time.Time {
	if !override.IsZero() {
		return override
	}

	return timeutil.TodayIn(s.resolveLocation(ctx, userID, headerTimezone))
}

func (s *Service) resolveLocation(ctx context.Context, userID, headerTimezone string) *time.Location {
	if timezone := strings.TrimSpace(headerTimezone); timezone != "" {
		if loc, err := time.LoadLocation(timezone); err == nil {
			return loc
		}
	}

	if s.timezones != nil {
		if timezone, err := s.timezones.GetTimezone(ctx, userID); err == nil {
			if loc, loadErr := time.LoadLocation(strings.TrimSpace(timezone)); loadErr == nil {
				return loc
			}
		}
	}

	return timeutil.DefaultLocation()
}
