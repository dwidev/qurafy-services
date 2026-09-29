package push

import (
	"context"
	"fmt"

	"firebase.google.com/go/v4/messaging"

	"qurafy-services/internal/reminder/job"
)

// FCMSender delivers reminders through Firebase Cloud Messaging. It is the only
// place in the reminder feature that talks to the provider, so the job itself
// can be exercised with a fake.
type FCMSender struct {
	client *messaging.Client
}

// NewFCMSender wraps a messaging client.
func NewFCMSender(client *messaging.Client) *FCMSender {
	return &FCMSender{client: client}
}

// Send delivers one reminder to every token of one reader in a single multicast
// call.
//
// The per-token results matter twice over: the count of successes decides
// whether the delivery counts at all, and the tokens the provider reports as
// unregistered are collected so they can be switched off. Their error text is
// deliberately discarded — it can echo the token back, and tokens must never
// reach a log.
func (s *FCMSender) Send(ctx context.Context, message job.PushMessage) (job.PushResult, error) {
	if len(message.Tokens) == 0 {
		return job.PushResult{}, nil
	}

	multicast := &messaging.MulticastMessage{
		Tokens: message.Tokens,
		Notification: &messaging.Notification{
			Title: message.Title,
			Body:  message.Body,
		},
		Data: message.Data,
	}

	response, err := s.client.SendEachForMulticast(ctx, multicast)
	if err != nil {
		return job.PushResult{}, fmt.Errorf("send reminder multicast: %w", err)
	}

	result := job.PushResult{
		SuccessCount: response.SuccessCount,
		FailureCount: response.FailureCount,
	}

	if response.SuccessCount > 0 {
		for _, sendResponse := range response.Responses {
			if sendResponse.Success {
				result.MessageID = sendResponse.MessageID
				break
			}
		}
	}

	for index, sendResponse := range response.Responses {
		if sendResponse.Success {
			continue
		}

		if messaging.IsUnregistered(sendResponse.Error) && index < len(message.Tokens) {
			result.StaleTokens = append(result.StaleTokens, message.Tokens[index])
		}
	}

	return result, nil
}
