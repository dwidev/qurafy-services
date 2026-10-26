package job

import (
	"context"
	"time"
)

// Projection is what a delivered reminder hands to the notification centre so it
// can appear in the reader's list.
//
// It carries the text that was actually sent rather than a reference to the copy
// catalogue: the list is a record of what the reader was told, and re-rendering
// it later would silently rewrite history whenever the wording changes.
type Projection struct {
	UserID        string
	ReminderLogID string
	PlanID        *string
	Kind          string
	Title         string
	Body          string
	LocalDate     time.Time
}

// ListProjector writes the list row for a delivered reminder. It is implemented
// by an adapter in cmd/api, so the reminder domain never imports the
// notification domain.
type ListProjector interface {
	ProjectReminder(ctx context.Context, projection Projection) error
}

// WithProjector wires the notification list. It is optional: with no projector,
// reminders are delivered exactly as before and simply have no list row.
func (j *Job) WithProjector(projector ListProjector) *Job {
	j.projector = projector

	return j
}

// project writes the list row, swallowing failure.
//
// Swallowing is deliberate. The push has already reached the reader; a missing
// list row is a soft failure, and letting it fail the delivery would mark a
// successful send as failed and lose the record of it.
//
// It is swallowed but not silent. The reader was told something that the list
// will not show, and that gap is invisible from the outside: without this line
// the only trace of it is a reader reporting a notification they cannot find.
// Only identifiers are logged — the title and body are the message itself and
// never belong in a log.
func (j *Job) project(ctx context.Context, projection Projection) {
	if j.projector == nil {
		return
	}

	if err := j.projector.ProjectReminder(ctx, projection); err != nil {
		j.logger.Error("record reminder in the notification list",
			"log_id", projection.ReminderLogID,
			"kind", projection.Kind,
			"user_id", projection.UserID,
			"error", err,
		)
	}
}
