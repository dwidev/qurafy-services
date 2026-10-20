package entity

// Timezone is the user's IANA timezone, used to compute local wall-clock times
// (e.g. reminder send hours) without asking the client on every request.
type Timezone struct {
	UserID   string `json:"userId"`
	Timezone string `json:"timezone"`
}

// DefaultTimezone is the fallback when a user has never set one.
const DefaultTimezone = "Asia/Jakarta"
