package entity

// PrayerKey identifies one of the five daily obligatory prayers. The set is
// fixed in code, not in a table: "five per day" is guaranteed by this catalogue,
// and prayer_logs only records the ones marked done.
type PrayerKey string

const (
	PrayerSubuh   PrayerKey = "subuh"
	PrayerDzuhur  PrayerKey = "dzuhur"
	PrayerAshar   PrayerKey = "ashar"
	PrayerMaghrib PrayerKey = "maghrib"
	PrayerIsya    PrayerKey = "isya"
)

// PrayerDefinition is one fixed row of the catalogue.
type PrayerDefinition struct {
	Key     PrayerKey
	Title   string
	IconKey string
}

// PrayerCatalog is the canonical, ordered list. Provision piles nothing: reads
// synthesise all five from here and join prayer_logs for today's done flags.
var PrayerCatalog = []PrayerDefinition{
	{Key: PrayerSubuh, Title: "Subuh", IconKey: "sunrise"},
	{Key: PrayerDzuhur, Title: "Dzuhur", IconKey: "sun"},
	{Key: PrayerAshar, Title: "Ashar", IconKey: "cloudSun"},
	{Key: PrayerMaghrib, Title: "Maghrib", IconKey: "sunset"},
	{Key: PrayerIsya, Title: "Isya", IconKey: "moon"},
}

// ValidPrayerKey reports whether key belongs to the fixed catalogue.
func ValidPrayerKey(key string) bool {
	for _, prayer := range PrayerCatalog {
		if string(prayer.Key) == key {
			return true
		}
	}

	return false
}

// PrayerItem is one checklist row on the wire.
type PrayerItem struct {
	PrayerKey PrayerKey `json:"prayerKey"`
	Title     string    `json:"title"`
	IconKey   string    `json:"iconKey"`
	Done      bool      `json:"done"`
}

// PrayerChecklist is the daily 5-item checklist.
type PrayerChecklist struct {
	Date      string       `json:"date"`
	Total     int          `json:"total"`
	DoneCount int          `json:"doneCount"`
	Items     []PrayerItem `json:"items"`
}

// PrayerToggleResult is the PUT prayer entry response.
type PrayerToggleResult struct {
	Date      string    `json:"date"`
	PrayerKey PrayerKey `json:"prayerKey"`
	Done      bool      `json:"done"`
	DoneCount int       `json:"doneCount"`
	Total     int       `json:"total"`
}
