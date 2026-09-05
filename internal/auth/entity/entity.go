package entity

import "time"

type User struct {
	ID          string
	FirebaseUID string
	Name        string
	Email       string
	Image       *string
}

type FirebaseIdentity struct {
	FirebaseUID string
	Name        string
	Email       string
	Image       string
}

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
}

type RefreshToken struct {
	ID        string
	UserID    string
	Hash      string
	ExpiresAt time.Time
	RevokedAt *time.Time
}
