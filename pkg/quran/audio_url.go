package quran

import "strings"

// FormatAudioURL normalises a QF audio URL to an absolute https URL. QF has
// served absolute URLs, scheme-relative URLs, and bare relative paths over
// time, so every caller gets the same treatment in one place.
func FormatAudioURL(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return ""
	}

	if strings.HasPrefix(u, "https://") {
		return u
	}
	if strings.HasPrefix(u, "http://") {
		return "https://" + strings.TrimPrefix(u, "http://")
	}
	if strings.HasPrefix(u, "//") {
		return "https:" + u
	}

	trimmed := strings.TrimPrefix(u, "/")
	if strings.HasPrefix(trimmed, "mirrors.quranicaudio.com/") ||
		strings.HasPrefix(trimmed, "verses.quran.com/") ||
		strings.HasPrefix(trimmed, "download.quranicaudio.com/") {
		return "https://" + trimmed
	}

	return "https://verses.quran.com/" + trimmed
}
