package entity

import "time"

type User struct {
	ID          string  `json:"id"`
	FirebaseUID string  `json:"firebaseUid"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	Image       *string `json:"image,omitempty"`
}

type FirebaseIdentity struct {
	FirebaseUID string
	Name        string
	Email       string
	Image       string
}

type TokenPair struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
}

type AuthResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresIn    int64  `json:"expiresIn"`
	User         User   `json:"user"`
}

type RefreshToken struct {
	ID        string
	UserID    string
	Hash      string
	FamilyID  string
	ExpiresAt time.Time
	RevokedAt *time.Time
}
