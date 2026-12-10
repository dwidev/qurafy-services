// Package push carries the transport-neutral push contract shared by every
// feature that notifies a device. It lives in pkg rather than inside a domain
// because both the reminder job and the notification job deliver through it,
// and neither domain should have to import the other to obtain the types.
package push

import "context"

// Message is one notification addressed to one reader's devices. The text is
// composed by this service, never by the app, and the data map carries only
// identifiers: no note contents, no reflections.
type Message struct {
	Title  string
	Body   string
	Data   map[string]string
	Tokens []string
	// ChannelID names the Android notification channel to post to. It must match
	// a channel the app registers; an empty value falls back to the provider's own
	// channel, which the app does not control.
	ChannelID string
	// Silent delivers the Data map without a visible notification. It is how the
	// server tells the app to refresh without interrupting the reader; Title and
	// Body are ignored when this is set.
	Silent bool
}

// The Android notification channels the app registers. FCM posts to the channel
// named by Message.ChannelID, so the two sides share these ids as part of the
// push contract.
const (
	// ChannelReminders carries the plan's reminders.
	ChannelReminders = "qurafy_reminders"
	// ChannelNotifications carries the daily verse and achievements.
	ChannelNotifications = "qurafy_notifications"
	// ChannelSubscription carries subscription state changes. The app registers
	// it separately so a reader can tune billing notices without losing the rest.
	ChannelSubscription = "qurafy_subscription"
)

// Result is the outcome of one multicast send. StaleTokens holds the tokens the
// provider reported as gone, so they can be switched off rather than retried
// forever. The provider's raw error text is deliberately not carried here: it
// can echo the token back, and tokens must never be logged.
type Result struct {
	SuccessCount int
	FailureCount int
	MessageID    string
	StaleTokens  []string
}

// Sender delivers a push message. Callers depend on this interface rather than
// on a provider client, so a tick can be exercised without a network.
type Sender interface {
	Send(ctx context.Context, message Message) (Result, error)
}
