package job

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"qurafy-services/internal/notification/usecase"
	"qurafy-services/pkg/push"
)

// panickingSender panics inside Send, standing in for a nil dereference in a
// mapper or a provider client that blows up on a malformed response.
type panickingSender struct {
	sends int
	mu    sync.Mutex
}

func (s *panickingSender) Send(context.Context, push.Message) (push.Result, error) {
	s.mu.Lock()
	s.sends++
	s.mu.Unlock()

	panic("sender exploded")
}

func (s *panickingSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.sends
}

// TestDeliverAllSurvivesPanic guards the recover in the delivery goroutine. The
// job shares a process with the HTTP server, and each delivery runs in a
// goroutine detached from safeTick's recover, so a panic here would otherwise
// take the whole API down. Without the in-goroutine recover this test process
// dies and the suite fails.
func TestDeliverAllSurvivesPanic(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

	sender := &panickingSender{}
	job := New(nil, sender, nil, logger, DefaultOptions())

	dispatches := []usecase.Dispatch{
		{ItemID: "item-1", UserID: "user-1"},
		{ItemID: "item-2", UserID: "user-2"},
	}

	// A panic escaping a goroutine cannot be recovered by the test, so reaching
	// the assertion below is itself the proof that deliverAll contained it.
	job.deliverAll(context.Background(), dispatches)

	if sender.count() == 0 {
		t.Fatal("the sender was never called; the panic did not originate in the delivery")
	}

	if !strings.Contains(buf.String(), "notification delivery panicked") {
		t.Errorf("expected the panic to be logged, got: %s", buf.String())
	}

	if !strings.Contains(buf.String(), "item-1") {
		t.Errorf("expected the panicking dispatch id in the log, got: %s", buf.String())
	}
}
