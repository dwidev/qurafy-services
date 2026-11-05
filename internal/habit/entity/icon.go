package entity

// IconCatalog is the allowed set of Lucide icon keys for user-created habits.
// The five prayer icons are part of it too, but prayer rows draw their icon
// from PrayerCatalog, not from this list being accepted as create input.
var IconCatalog = []string{
	"sunrise",
	"sun",
	"cloudSun",
	"sunset",
	"moon",
	"star",
	"bookOpen",
	"book",
	"heart",
	"handHeart",
	"activity",
	"droplet",
	"bed",
}

// ValidIconKey reports whether key belongs to IconCatalog.
func ValidIconKey(key string) bool {
	for _, icon := range IconCatalog {
		if icon == key {
			return true
		}
	}

	return false
}
