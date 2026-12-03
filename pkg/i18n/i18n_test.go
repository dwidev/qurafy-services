package i18n

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"testing"
)

func TestT_ReadsEachLocale(t *testing.T) {
	if got := T(LocaleID, "reminder.daily.title"); got != "Waktunya membaca" {
		t.Errorf("id title = %q", got)
	}

	if got := T(LocaleEN, "reminder.daily.title"); got != "Time to read" {
		t.Errorf("en title = %q", got)
	}
}

func TestT_FormatsPlaceholders(t *testing.T) {
	got := T(LocaleEN, "notification.group.relayOpened.body", 3)
	want := "3 relay portions are ready to take over. If you have time, take one — help your group move forward."

	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A key that exists in the default language but not in English falls back to
// Indonesian instead of showing the key or an empty message.
func TestT_FallsBackToDefaultWhenEnglishIsMissing(t *testing.T) {
	const key = "reminder.daily.textForFallbackTest"

	catalog(LocaleID)[key] = "teks cadangan"
	t.Cleanup(func() { delete(catalog(LocaleID), key) })

	if _, exists := catalog(LocaleEN)[key]; exists {
		t.Fatal("test key must not exist in the English catalogue")
	}

	if got := T(LocaleEN, key); got != "teks cadangan" {
		t.Errorf("fallback = %q, want the Indonesian template", got)
	}
}

func TestT_MissingKeyReturnsEmptyNotTheKey(t *testing.T) {
	if got := T(LocaleEN, "no.such.key"); got != "" {
		t.Errorf("missing key returned %q, want empty", got)
	}
}

func TestResolve(t *testing.T) {
	cases := map[string]Locale{
		"":                        LocaleID,
		"en":                      LocaleEN,
		"id":                      LocaleID,
		"en-US,en;q=0.9":          LocaleEN,
		"id-ID,id;q=0.9,en;q=0.8": LocaleID,
		"fr-FR,fr;q=0.9":          LocaleID,
		"en;q=0.4,id;q=0.8":       LocaleID,
		"en;q=0.9,id;q=0.8":       LocaleEN,
		"in-ID":                   LocaleID,
		"en;q=oops":               LocaleID,
		"  EN-us  ":               LocaleEN,
	}

	for header, want := range cases {
		if got := Resolve(header); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", header, got, want)
		}
	}
}

func TestFromContext_Defaults(t *testing.T) {
	if got := FromContext(context.Background()); got != Default {
		t.Errorf("bare context = %q, want %q", got, Default)
	}

	ctx := WithLocale(context.Background(), LocaleEN)
	if got := FromContext(ctx); got != LocaleEN {
		t.Errorf("context locale = %q, want en", got)
	}
}

var placeholderPattern = regexp.MustCompile(`%[sdvq]`)

// Every key exists in both languages, and the placeholder set is identical, so a
// translation can never drop or add an argument the caller passes.
func TestCatalogs_Parity(t *testing.T) {
	id := catalog(LocaleID)
	en := catalog(LocaleEN)

	for key, idText := range id {
		enText, ok := en[key]
		if !ok {
			t.Errorf("%s is missing from en.json", key)
			continue
		}

		if got, want := placeholderSequence(enText), placeholderSequence(idText); got != want {
			t.Errorf("%s placeholders = %v, want %v", key, got, want)
		}
	}

	for key := range en {
		if _, ok := id[key]; !ok {
			t.Errorf("%s is missing from id.json", key)
		}
	}
}

func placeholderSequence(text string) string {
	matches := placeholderPattern.FindAllString(text, -1)
	sort.Strings(matches)

	return strings.Join(matches, ",")
}

func BenchmarkResolve(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Resolve("en-US,en;q=0.9")
	}
}

func BenchmarkResolveFastPath(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = Resolve("en")
	}
}

func BenchmarkTWithoutArgs(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = T(LocaleID, "reminder.daily.title")
	}
}

func BenchmarkTWithArgs(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = T(LocaleID, "notification.group.relayOpened.body", 3)
	}
}

func TestResolveForUser(t *testing.T) {
	cases := []struct {
		header string
		stored string
		want   Locale
	}{
		{"en", "id", LocaleEN},
		{"id", "en", LocaleID},
		{"", "en", LocaleEN},
		{"fr", "en", LocaleEN},
		{"", "fr", LocaleID},
		{"", "", LocaleID},
	}

	for _, tc := range cases {
		if got := ResolveForUser(tc.header, tc.stored); got != tc.want {
			t.Errorf("ResolveForUser(%q, %q) = %q, want %q", tc.header, tc.stored, got, tc.want)
		}
	}
}

func TestResolveForPush(t *testing.T) {
	cases := map[string]Locale{
		"en": LocaleEN,
		"id": LocaleID,
		"EN": LocaleEN,
		"":   LocaleID,
		"fr": LocaleID,
		"xx": LocaleID,
	}

	for stored, want := range cases {
		if got := ResolveForPush(stored); got != want {
			t.Errorf("ResolveForPush(%q) = %q, want %q", stored, got, want)
		}
	}
}
