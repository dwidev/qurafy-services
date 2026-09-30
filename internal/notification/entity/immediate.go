package entity

import "qurafy-services/pkg/push"

type ImmediateData struct {
	ItemID  string
	UserID  string
	Kind    Kind
	Title   string
	Body    string
	Payload map[string]string
	Tokens  []string
}

func (i *ImmediateData) ToPushMessage() push.Message {
	return push.Message{
		Title:  i.Title,
		Body:   i.Body,
		Data:   i.Payload,
		Tokens: i.Tokens,
	}
}
