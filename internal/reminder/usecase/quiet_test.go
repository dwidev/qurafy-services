package usecase

import (
	"testing"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/quiethours"
)

// The window arithmetic itself is tested in pkg/quiethours. What is left here is
// the reminder-specific validation, because only it emits the reminder error
// codes the app matches on.
func TestQuietHours_Validate(t *testing.T) {
	cases := []struct {
		name  string
		quiet quiethours.QuietHours
		want  *apperror.Error
	}{
		{name: "disabled with equal edges is allowed", quiet: quiethours.QuietHours{Enabled: false, StartMinutes: 0, EndMinutes: 0}},
		{name: "a normal sleep window passes", quiet: window(22, 0, 4, 30)},
		{name: "zero length window is rejected", quiet: window(8, 0, 8, 0), want: apperror.ErrReminderQuietHoursInvalid},
		{name: "start out of range is rejected", quiet: quiethours.QuietHours{Enabled: true, StartMinutes: 1440, EndMinutes: 600}, want: apperror.ErrReminderQuietHoursInvalid},
		{name: "end out of range is rejected", quiet: quiethours.QuietHours{Enabled: true, StartMinutes: 600, EndMinutes: 2000}, want: apperror.ErrReminderQuietHoursInvalid},
		{name: "a window leaving exactly four hours passes", quiet: quiethours.QuietHours{Enabled: true, StartMinutes: 0, EndMinutes: 1200}},
		{name: "a window leaving less than four hours is rejected", quiet: quiethours.QuietHours{Enabled: true, StartMinutes: 0, EndMinutes: 1201}, want: apperror.ErrReminderQuietHoursTooLong},
		{name: "a wrapping window leaving almost nothing is rejected", quiet: quiethours.QuietHours{Enabled: true, StartMinutes: 1319, EndMinutes: 1260}, want: apperror.ErrReminderQuietHoursTooLong},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := ValidateQuietHours(testCase.quiet)
			if testCase.want == nil {
				if err != nil {
					t.Fatalf("expected no error, got %v", err)
				}

				return
			}

			if got := apperror.As(err); got.Code != testCase.want.Code {
				t.Errorf("expected %s, got %v", testCase.want.Code, err)
			}
		})
	}
}

func window(startHour, startMinute, endHour, endMinute int) quiethours.QuietHours {
	return quiethours.QuietHours{
		Enabled:      true,
		StartMinutes: startHour*60 + startMinute,
		EndMinutes:   endHour*60 + endMinute,
	}
}
