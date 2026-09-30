package config

import (
	"testing"
	"time"
)

func TestValidateReminderWindow(t *testing.T) {
	cases := []struct {
		name    string
		tick    time.Duration
		catchUp time.Duration
		wantErr bool
	}{
		{name: "a window larger than the tick passes", tick: 5 * time.Minute, catchUp: 2 * time.Hour},
		{name: "a window equal to the tick passes", tick: 5 * time.Minute, catchUp: 5 * time.Minute},
		{name: "a window smaller than the tick is rejected", tick: 5 * time.Minute, catchUp: time.Minute, wantErr: true},
		{name: "an unparsed tick is not judged", tick: 0, catchUp: time.Minute},
		{name: "an unparsed window is not judged", tick: 5 * time.Minute, catchUp: 0},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateReminderWindow(testCase.tick, testCase.catchUp)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}
