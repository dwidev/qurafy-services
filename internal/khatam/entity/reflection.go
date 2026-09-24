package entity

import "time"

type ScheduleReflection struct {
	ID               string    `json:"id"`
	ScheduleID       string    `json:"scheduleId"`
	PlanID           string    `json:"planId"`
	UserID           string    `json:"userId"`
	FeelingEmoji     string    `json:"feelingEmoji"`
	FeelingLabel     string    `json:"feelingLabel"`
	EncryptedContent string    `json:"encryptedContent"`
	EncryptionIv     *string   `json:"encryptionIv,omitempty"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

type CreateReflectionInput struct {
	FeelingEmoji     string  `json:"feelingEmoji"`
	FeelingLabel     string  `json:"feelingLabel"`
	EncryptedContent string  `json:"encryptedContent"`
	EncryptionIv     *string `json:"encryptionIv,omitempty"`
}
