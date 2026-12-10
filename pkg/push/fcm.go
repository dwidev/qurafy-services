package push

import (
	"context"
	"fmt"

	"firebase.google.com/go/v4/messaging"
)

// FCMSender delivers pushes through Firebase Cloud Messaging. It is the only
// place in the service that talks to the provider, so every caller can be
// exercised with a fake.
type FCMSender struct {
	client *messaging.Client
}

// NewFCMSender wraps a messaging client.
func NewFCMSender(client *messaging.Client) *FCMSender {
	return &FCMSender{client: client}
}

// Send delivers one message to every token of one reader in a single multicast
// call.
//
// The per-token results matter twice over: the count of successes decides
// whether the delivery counts at all, and the tokens the provider reports as
// unregistered are collected so they can be switched off. Their error text is
// deliberately discarded — it can echo the token back, and tokens must never
// reach a log.
func (s *FCMSender) Send(ctx context.Context, message Message) (Result, error) {
	if len(message.Tokens) == 0 {
		return Result{}, nil
	}

	multicast := &messaging.MulticastMessage{
		Tokens: message.Tokens,
		Data:   message.Data,
	}

	if message.Silent {
		// Data-only: high priority wakes the app, and content-available lets iOS
		// hand the payload over without showing a banner.
		multicast.Android = &messaging.AndroidConfig{Priority: "high"}
		multicast.APNS = &messaging.APNSConfig{
			Payload: &messaging.APNSPayload{Aps: &messaging.Aps{ContentAvailable: true}},
		}
	} else {
		multicast.Notification = &messaging.Notification{
			Title: message.Title,
			Body:  message.Body,
		}
		multicast.Android = &messaging.AndroidConfig{
			Priority: "high",
			Notification: &messaging.AndroidNotification{
				ChannelID: message.ChannelID,
				Sound:     "default",
			},
		}
	}

	response, err := s.client.SendEachForMulticast(ctx, multicast)
	if err != nil {
		return Result{}, fmt.Errorf("send push multicast: %w", err)
	}

	result := Result{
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
