package job_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	notificationjob "qurafy-services/internal/notification/job"
	reminderjob "qurafy-services/internal/reminder/job"
)

func decodeRecords(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()

	records := make([]map[string]any, 0, 1)
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		if line == "" {
			continue
		}

		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatalf("invalid log line %q: %v", line, err)
		}

		records = append(records, record)
	}

	return records
}

// The jobs share one logger with the HTTP surface in the api process, so each
// must tag its lines with a component. Without it, an operator cannot pull one
// job's trace out of the stream without reading message text.
func TestNotificationJobTagsItsComponent(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	job := notificationjob.New(nil, nil, nil, logger, notificationjob.DefaultOptions())

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	job.Run(ctx)

	records := decodeRecords(t, &buf)
	if len(records) == 0 {
		t.Fatal("expected the job to log its lifecycle")
	}

	for _, record := range records {
		if record["component"] != "notification_job" {
			t.Errorf("expected component=notification_job, got %v on %q", record["component"], record["msg"])
		}
	}
}

func TestReminderJobTagsItsComponent(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	job := reminderjob.New(nil, nil, nil, logger, reminderjob.Options{Interval: time.Minute})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	job.Run(ctx)

	records := decodeRecords(t, &buf)
	if len(records) == 0 {
		t.Fatal("expected the job to log its lifecycle")
	}

	for _, record := range records {
		if record["component"] != "reminder_job" {
			t.Errorf("expected component=reminder_job, got %v on %q", record["component"], record["msg"])
		}
	}
}
