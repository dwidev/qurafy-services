package usecase

import (
	"strconv"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quiethours"
)

// ValidateQuietHours checks the quiet window is usable. Start equal to end is
// refused rather than guessed at: a zero-length window is either "no quiet
// hours at all" or "quiet all day", and those need opposite handling. A window
// that leaves too little of the day free is refused because it would make most
// send hours impossible to place, which BR-REM-4 would then have to cancel.
//
// The arithmetic lives in pkg/quiethours; only the reminder-specific error
// codes live here.
func ValidateQuietHours(quiet quiethours.QuietHours) error {
	if !quiet.Enabled {
		return nil
	}

	if quiet.StartMinutes < 0 || quiet.StartMinutes > quiethours.MaxQuietHoursMinute {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.startMinutes must be between 0 and 1439")
	}

	if quiet.EndMinutes < 0 || quiet.EndMinutes > quiethours.MaxQuietHoursMinute {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.endMinutes must be between 0 and 1439")
	}

	if quiet.StartMinutes == quiet.EndMinutes {
		return apperror.WithMessage(apperror.ErrReminderQuietHoursInvalid, "quietHours.startMinutes and endMinutes must differ")
	}

	allowed := quiethours.AllowedMinutesPerDay(quiet)
	if allowed < quiethours.MinAllowedWindowMinute {
		return apperror.WithMessage(
			apperror.ErrReminderQuietHoursTooLong,
			"quietHours "+quiethours.Label(quiet)+" leaves "+strconv.Itoa(allowed)+
				" minutes free per day; at least "+strconv.Itoa(quiethours.MinAllowedWindowMinute)+" are required",
		)
	}

	return nil
}
