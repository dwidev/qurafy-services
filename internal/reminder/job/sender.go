package job

import "context"

// PushMessage is one notification addressed to one reader's devices. The text
// is composed by this service, never by the app (BR-REM-5), and the data map
// carries only identifiers: no note contents, no reflections (BR-REM-7).
type PushMessage struct {
	Title  string
	Body   string
	Data   map[string]string
	Tokens []string
}

// PushResult is the outcome of one multicast send. StaleTokens holds the tokens
// the provider reported as gone, so they can be switched off rather than
// retried forever. The provider's raw error text is deliberately not carried
// here: it can echo the token back, and tokens must never be logged.
type PushResult struct {
	SuccessCount int
	FailureCount int
	MessageID    string
	StaleTokens  []string
}

// Sender delivers a push message. The reminder job depends on this interface
// rather than on a provider client, so a tick can be exercised without a
// network.
type Sender interface {
	Send(ctx context.Context, message PushMessage) (PushResult, error)
}
