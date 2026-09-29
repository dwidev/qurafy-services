package entity

import "time"

// The candidate pool is bounded by translation length, which is the only proxy
// the schema offers for "readable in fifteen seconds". It is a product-tuning
// knob: changing either bound changes the pool length and therefore every
// future date's pick. That is safe because a published pick is frozen.
const (
	HikmahMinTranslationChars = 40
	HikmahMaxTranslationChars = 300
)

// SelectionAlgoRotationV1 names the picking algorithm, so a future version can
// coexist with rows already published under this one.
const SelectionAlgoRotationV1 = "rotation_v1"

// poolEpoch anchors the day index. Any fixed date works; it must never move, or
// every future pick changes.
var poolEpoch = time.Date(1970, 1, 1, 0, 0, 0, 0, time.UTC)

// DailyVerse is the frozen record of which verse was published on a date.
// verse_date is the primary key, so a date can never hold two verses.
type DailyVerse struct {
	VerseDate     time.Time
	VerseID       int
	SelectionAlgo string
	PushTitle     string
	PushBody      string
}

// HikmahVerse is one entry of the candidate pool, carrying only what a message
// needs.
type HikmahVerse struct {
	ID            int
	VerseKey      string
	SurahID       int
	VerseNumber   int
	TranslationID string
	SurahNameID   string
	SurahNameEN   string
}

// SurahName returns the Indonesian name, falling back to the English one for
// the surahs the seed did not translate.
func (v HikmahVerse) SurahName() string {
	if v.SurahNameID != "" {
		return v.SurahNameID
	}

	return v.SurahNameEN
}

// PoolIndexForDate returns the pool position for a local calendar date.
//
// Rotation by a whole number of days guarantees the entire pool is traversed
// before any verse repeats. Hashing the date gives no such guarantee: collisions
// produce near-repeats, and the birthday effect makes them likely well before
// the pool is exhausted. For a devotional product, repetition is the visible
// failure, so full-cycle coverage is the property that matters.
//
// The date is normalised to UTC midnight of the *calendar* date, which is what
// makes the pick location-independent: 2026-09-29 yields the same index whether
// it is resolved in Jakarta or Cairo. Two readers in different zones may still
// receive different verses at the same instant, because they are living
// different dates (BR-NOTIF-6).
//
// A non-positive pool size returns 0 so a missing corpus cannot panic.
func PoolIndexForDate(poolSize int, localDate time.Time) int {
	if poolSize <= 0 {
		return 0
	}

	year, month, day := localDate.Date()
	normalised := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)

	days := int(normalised.Sub(poolEpoch).Hours() / 24)
	if days < 0 {
		days = -days
	}

	return days % poolSize
}

// HikmahDedupKey is the idempotency key for one reader's verse on one date.
func HikmahDedupKey(localDate time.Time) string {
	year, month, day := localDate.Date()

	return "hikmah:" + time.Date(year, month, day, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
}

// ReminderDedupKey is the key for the list row projected from a delivered
// reminder. It differs per delivery, and the prefix keeps it from ever
// colliding with an achievement key.
func ReminderDedupKey(reminderLogID string) string {
	return "reminder:" + reminderLogID
}
