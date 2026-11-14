package handler

import (
	"encoding/json"
	"testing"
)

func TestUpdateHabitRequest_ReminderTimeTriState(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantSet bool
		want    *string
	}{
		{name: "omitted", body: `{}`, wantSet: false, want: nil},
		{name: "null", body: `{"reminderTime":null}`, wantSet: true, want: nil},
		{name: "value", body: `{"reminderTime":"05:00"}`, wantSet: true, want: stringPointer("05:00")},
	}

	for _, test := range tests {
		var request updateHabitRequest
		if err := json.Unmarshal([]byte(test.body), &request); err != nil {
			t.Fatalf("%s: unexpected error: %v", test.name, err)
		}
		if request.ReminderTime.Set != test.wantSet {
			t.Fatalf("%s: set = %v, want %v", test.name, request.ReminderTime.Set, test.wantSet)
		}
		if test.want == nil {
			if request.ReminderTime.Value != nil {
				t.Fatalf("%s: value = %q, want nil", test.name, *request.ReminderTime.Value)
			}
			continue
		}
		if request.ReminderTime.Value == nil || *request.ReminderTime.Value != *test.want {
			t.Fatalf("%s: unexpected value %v", test.name, request.ReminderTime.Value)
		}
	}
}

func TestUpdateHabitRequest_ReminderTimeRejectsNonString(t *testing.T) {
	var request updateHabitRequest
	if err := json.Unmarshal([]byte(`{"reminderTime":5}`), &request); err == nil {
		t.Fatalf("expected error for non-string reminderTime")
	}
}

func stringPointer(value string) *string { return &value }
