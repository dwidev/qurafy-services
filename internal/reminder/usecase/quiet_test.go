package usecase

import (
	"testing"
	"time"

	"qurafy-services/internal/reminder/entity"
	"qurafy-services/pkg/apperror"
)

func jakarta(t *testing.T) *time.Location {
	t.Helper()

	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load Asia/Jakarta: %v", err)
	}

	return loc
}

func quiet(startHour, startMinute, endHour, endMinute int) entity.QuietHours {
	return entity.QuietHours{
		Enabled:      true,
		StartMinutes: startHour*60 + startMinute,
		EndMinutes:   endHour*60 + endMinute,
	}
}

// TestQuietHours_ResolveSendSlot walks the case table from the technical
// requirements. The expectations were derived by hand; the point of the table is
// that reasoning about this in prose gets it wrong.
func TestQuietHours_ResolveSendSlot(t *testing.T) {
	loc := jakarta(t)
	day := time.Date(2026, 9, 29, 0, 0, 0, 0, loc)
	sleep := quiet(22, 0, 4, 30)

	cases := []struct {
		name     string
		sendHour int
		quiet    entity.QuietHours
		want     string
		wantOK   bool
	}{
		{name: "quiet hours off returns the chosen hour", sendHour: 20, quiet: entity.QuietHours{}, want: "20:00", wantOK: true},
		{name: "outside the window is untouched", sendHour: 20, quiet: sleep, want: "20:00", wantOK: true},
		{name: "just before the window shifts backward", sendHour: 21, quiet: sleep, want: "21:00", wantOK: true},
		{name: "inside the window shifts to a minute before it", sendHour: 22, quiet: sleep, want: "21:59", wantOK: true},
		{name: "late night shifts backward, not past midnight", sendHour: 23, quiet: sleep, want: "21:59", wantOK: true},
		{name: "past midnight shifts forward to the window end", sendHour: 4, quiet: sleep, want: "04:30", wantOK: true},
		{name: "too far from either edge is cancelled", sendHour: 2, quiet: sleep, want: "", wantOK: false},
		{name: "midnight is too far from either edge", sendHour: 0, quiet: sleep, want: "", wantOK: false},
		{name: "after the window is untouched", sendHour: 5, quiet: sleep, want: "05:00", wantOK: true},
		{name: "the nearer edge wins even when the far one fits", sendHour: 12, quiet: quiet(11, 0, 14, 0), want: "10:59", wantOK: true},
		{name: "forward wins once backward is out of budget", sendHour: 13, quiet: quiet(11, 0, 14, 0), want: "14:00", wantOK: true},
		{name: "forward one minute over budget loses to backward", sendHour: 12, quiet: quiet(11, 0, 14, 1), want: "10:59", wantOK: true},
		{name: "starting exactly on the window edge steps back a minute", sendHour: 23, quiet: quiet(23, 0, 23, 45), want: "22:59", wantOK: true},
		{name: "a window opening on the chosen hour steps back a minute", sendHour: 12, quiet: quiet(12, 0, 13, 0), want: "11:59", wantOK: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			slot, ok := ResolveSendSlot(day, testCase.sendHour, testCase.quiet, loc)
			if ok != testCase.wantOK {
				t.Fatalf("expected ok=%v, got %v", testCase.wantOK, ok)
			}

			if !ok {
				return
			}

			if got := slot.In(loc).Format("15:04"); got != testCase.want {
				t.Errorf("expected %s, got %s", testCase.want, got)
			}

			if !entity.SameLocalDay(slot, day, loc) {
				t.Errorf("send time %s left the local day", slot.In(loc))
			}

			if IsQuietAt(slot.In(loc).Hour()*60+slot.In(loc).Minute(), testCase.quiet) {
				t.Errorf("resolved slot %s still lands inside quiet hours", slot.In(loc))
			}
		})
	}
}

func TestQuietHours_ResolveSendSlotKeepsTheSameDay(t *testing.T) {
	loc := jakarta(t)
	day := time.Date(2026, 9, 29, 0, 0, 0, 0, loc)

	slot, ok := ResolveSendSlot(day, 23, quiet(22, 0, 4, 30), loc)
	if !ok {
		t.Fatal("expected a resolved slot")
	}

	if slot.In(loc).Day() != 29 {
		t.Errorf("expected the send time to stay on the 29th, got %s", slot.In(loc))
	}
}

func TestQuietHours_Validate(t *testing.T) {
	cases := []struct {
		name  string
		quiet entity.QuietHours
		want  *apperror.Error
	}{
		{name: "disabled with equal edges is allowed", quiet: entity.QuietHours{Enabled: false, StartMinutes: 0, EndMinutes: 0}},
		{name: "a normal sleep window passes", quiet: quiet(22, 0, 4, 30)},
		{name: "zero length window is rejected", quiet: quiet(8, 0, 8, 0), want: apperror.ErrReminderQuietHoursInvalid},
		{name: "start out of range is rejected", quiet: entity.QuietHours{Enabled: true, StartMinutes: 1440, EndMinutes: 600}, want: apperror.ErrReminderQuietHoursInvalid},
		{name: "end out of range is rejected", quiet: entity.QuietHours{Enabled: true, StartMinutes: 600, EndMinutes: 2000}, want: apperror.ErrReminderQuietHoursInvalid},
		{name: "a window leaving exactly four hours passes", quiet: entity.QuietHours{Enabled: true, StartMinutes: 0, EndMinutes: 1200}},
		{name: "a window leaving less than four hours is rejected", quiet: entity.QuietHours{Enabled: true, StartMinutes: 0, EndMinutes: 1201}, want: apperror.ErrReminderQuietHoursTooLong},
		{name: "a wrapping window leaving almost nothing is rejected", quiet: entity.QuietHours{Enabled: true, StartMinutes: 1319, EndMinutes: 1260}, want: apperror.ErrReminderQuietHoursTooLong},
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

func TestQuietHours_NextSendSlotPrefersToday(t *testing.T) {
	loc := jakarta(t)
	sleep := quiet(22, 0, 4, 30)

	// 18:00 local, the 20:00 slot is still ahead today.
	from := time.Date(2026, 9, 29, 18, 0, 0, 0, loc)
	slot, ok := NextSendSlot(from, 20, sleep, loc)
	if !ok {
		t.Fatal("expected a slot")
	}

	if slot.In(loc).Day() != 29 || slot.In(loc).Hour() != 20 {
		t.Errorf("expected 2026-09-29 20:00, got %s", slot.In(loc))
	}
}

func TestQuietHours_NextSendSlotRollsToTomorrow(t *testing.T) {
	loc := jakarta(t)
	sleep := quiet(22, 0, 4, 30)

	// 21:30 local, the shifted 21:59 slot is still ahead today.
	from := time.Date(2026, 9, 29, 21, 30, 0, 0, loc)
	slot, ok := NextSendSlot(from, 23, sleep, loc)
	if !ok {
		t.Fatal("expected a slot")
	}

	if slot.In(loc).Day() != 29 {
		t.Errorf("expected the shifted slot today, got %s", slot.In(loc))
	}

	// 22:30 local is past the shifted slot, so it must roll to tomorrow.
	from = time.Date(2026, 9, 29, 22, 30, 0, 0, loc)
	slot, ok = NextSendSlot(from, 23, sleep, loc)
	if !ok {
		t.Fatal("expected a slot")
	}

	if slot.In(loc).Day() != 30 {
		t.Errorf("expected tomorrow, got %s", slot.In(loc))
	}
}

func TestQuietHours_NextSendSlotReportsNoUsableDay(t *testing.T) {
	loc := jakarta(t)
	from := time.Date(2026, 9, 29, 18, 0, 0, 0, loc)

	// Midnight is unresolvable inside this window on every day.
	if _, ok := NextSendSlot(from, 0, quiet(22, 0, 4, 30), loc); ok {
		t.Error("expected no usable slot")
	}
}

// TestQuietHours_ResolveSendSlotAcrossDST checks the algorithm leans on
// time.Date for DST rather than doing its own arithmetic. Indonesia has no DST,
// so the case runs in a zone that does.
func TestQuietHours_ResolveSendSlotAcrossDST(t *testing.T) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load America/New_York: %v", err)
	}

	// 2026-03-08 is the spring-forward day: 02:00 local does not exist.
	day := time.Date(2026, 3, 8, 0, 0, 0, 0, loc)

	slot, ok := ResolveSendSlot(day, 2, entity.QuietHours{}, loc)
	if !ok {
		t.Fatal("expected a resolved slot on the spring-forward day")
	}

	if slot.In(loc).Day() != 8 {
		t.Errorf("expected the slot to stay on the 8th, got %s", slot.In(loc))
	}

	// A quiet window that swallows the transition must still resolve or cancel
	// without panicking, and never leave the local day.
	slot, ok = ResolveSendSlot(day, 3, quiet(1, 0, 4, 0), loc)
	if ok && !entity.SameLocalDay(slot, day, loc) {
		t.Errorf("expected the slot to stay on the 8th, got %s", slot.In(loc))
	}
}
