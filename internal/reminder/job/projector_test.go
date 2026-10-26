package job

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

// failingProjector stands in for a notification list that refused the write.
type failingProjector struct {
	err error
}

func (p *failingProjector) ProjectReminder(context.Context, Projection) error {
	return p.err
}

// recordingProjector accepts everything and keeps what it was given.
type recordingProjector struct {
	projections []Projection
}

func (p *recordingProjector) ProjectReminder(_ context.Context, projection Projection) error {
	p.projections = append(p.projections, projection)

	return nil
}

func testJobWithLogger(buffer *bytes.Buffer) *Job {
	logger := slog.New(slog.NewJSONHandler(buffer, &slog.HandlerOptions{Level: slog.LevelDebug}))

	return New(nil, nil, nil, logger, DefaultOptions())
}

func sampleProjection() Projection {
	return Projection{
		UserID:        "user-1",
		ReminderLogID: "log-resume-1",
		Kind:          "resume",
		Title:         "Selamat kembali",
		Body:          "Jeda sudah selesai dan jadwalmu sudah disusun ulang.",
		LocalDate:     time.Date(2026, 10, 6, 0, 0, 0, 0, time.UTC),
	}
}

// A list write that fails leaves the reader with a notification they were told
// about and cannot find. The push still stands, so the tick must not fail — but
// the gap has to be recorded, or nothing in the system knows it happened.
func TestProjectLogsAFailedListWrite(t *testing.T) {
	var buffer bytes.Buffer

	job := testJobWithLogger(&buffer).WithProjector(&failingProjector{
		err: errors.New("insert failed"),
	})

	// Reaching the assertion is itself proof the failure did not panic or abort.
	job.project(context.Background(), sampleProjection())

	logged := buffer.String()

	if !strings.Contains(logged, "record reminder in the notification list") {
		t.Fatalf("expected the list write failure to be logged, got: %s", logged)
	}

	if !strings.Contains(logged, "log-resume-1") {
		t.Errorf("expected the reminder log id in the log, got: %s", logged)
	}

	if !strings.Contains(logged, "insert failed") {
		t.Errorf("expected the cause in the log, got: %s", logged)
	}
}

// The message itself must never reach a log. The title and body are what the
// reader was told, and a log is not the place for it.
func TestProjectKeepsTheMessageOutOfTheLog(t *testing.T) {
	var buffer bytes.Buffer

	job := testJobWithLogger(&buffer).WithProjector(&failingProjector{
		err: errors.New("insert failed"),
	})

	projection := sampleProjection()

	job.project(context.Background(), projection)

	logged := buffer.String()

	if strings.Contains(logged, projection.Title) {
		t.Errorf("the pushed title leaked into the log: %s", logged)
	}

	if strings.Contains(logged, projection.Body) {
		t.Errorf("the pushed body leaked into the log: %s", logged)
	}
}

// A successful write stays quiet: an error line on every delivered reminder
// would bury the failures it exists to surface.
func TestProjectDoesNotLogASuccessfulListWrite(t *testing.T) {
	var buffer bytes.Buffer

	projector := &recordingProjector{}

	job := testJobWithLogger(&buffer).WithProjector(projector)

	job.project(context.Background(), sampleProjection())

	if buffer.Len() != 0 {
		t.Errorf("expected no log output on success, got: %s", buffer.String())
	}

	if len(projector.projections) != 1 {
		t.Fatalf("projected %d rows, want 1", len(projector.projections))
	}
}

// Without a projector there is nothing to write and nothing to report: the job
// runs unchanged, which is what lets a deployment leave the list unwired.
func TestProjectIsANoOpWithoutAProjector(t *testing.T) {
	var buffer bytes.Buffer

	job := testJobWithLogger(&buffer)

	job.project(context.Background(), sampleProjection())

	if buffer.Len() != 0 {
		t.Errorf("expected no log output without a projector, got: %s", buffer.String())
	}
}
