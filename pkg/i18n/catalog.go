package i18n

import (
	"embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

//go:embed catalog/*.json
var catalogFiles embed.FS

// catalogs holds one flat key→template map per locale. It is built once at
// start; lookups never touch the filesystem.
var catalogs = loadCatalogs()

func loadCatalogs() map[Locale]map[string]string {
	loaded := make(map[Locale]map[string]string, 2)

	for _, locale := range []Locale{LocaleID, LocaleEN} {
		raw, err := catalogFiles.ReadFile("catalog/" + string(locale) + ".json")
		if err != nil {
			panic(fmt.Sprintf("i18n: read catalog %s: %v", locale, err))
		}

		var messages map[string]string
		if err := json.Unmarshal(raw, &messages); err != nil {
			panic(fmt.Sprintf("i18n: parse catalog %s: %v", locale, err))
		}

		loaded[locale] = messages
	}

	return loaded
}

func lookup(locale Locale, key string) string {
	if messages, ok := catalogs[locale]; ok {
		return messages[key]
	}

	return ""
}

func allStrings(locale Locale, prefix string) []string {
	messages := catalogs[locale]
	keys := make([]string, 0, len(messages))

	for key := range messages {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}

	sort.Strings(keys)

	texts := make([]string, 0, len(keys))
	for _, key := range keys {
		texts = append(texts, messages[key])
	}

	return texts
}

// catalog is exposed to tests in this package.
func catalog(locale Locale) map[string]string {
	return catalogs[locale]
}
