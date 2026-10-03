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

func TestValidateIAPSecrets(t *testing.T) {
	secrets := map[string]string{
		"play_store": "play-secret",
		"app_store":  "",
	}

	cases := []struct {
		name     string
		required []string
		wantErr  bool
	}{
		{name: "no required providers is the not-yet-connected state", required: nil},
		{name: "a required provider with a secret passes", required: []string{"play_store"}},
		{name: "a required provider with a blank secret is rejected", required: []string{"app_store"}, wantErr: true},
		{name: "an unknown provider name is rejected", required: []string{"epic_games"}, wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := validateIAPSecrets(testCase.required, secrets)

			if testCase.wantErr && err == nil {
				t.Fatal("expected an error")
			}

			if !testCase.wantErr && err != nil {
				t.Fatalf("expected no error, got %v", err)
			}
		})
	}
}

func TestOptionalList(t *testing.T) {
	cases := []struct {
		name  string
		value string
		want  int
	}{
		{name: "unset yields nil", value: "", want: 0},
		{name: "a single value yields one", value: "play_store", want: 1},
		{name: "whitespace and blanks are dropped", value: " play_store , , app_store ", want: 2},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Setenv("IAP_REQUIRED_PROVIDERS", testCase.value)

			got := optionalList("IAP_REQUIRED_PROVIDERS")
			if len(got) != testCase.want {
				t.Fatalf("expected %d values, got %d (%v)", testCase.want, len(got), got)
			}
		})
	}
}
