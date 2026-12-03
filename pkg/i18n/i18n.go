// Package i18n holds the server-side message catalogue. Text lives in embedded
// JSON files, is loaded once at start, and is looked up by key. Logs stay in
// English; only text a reader can see goes through this package.
package i18n

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

// Locale is a supported interface language. The app sends it in
// Accept-Language, but a background job has no request and falls back to
// Default.
type Locale string

const (
	LocaleID Locale = "id"
	LocaleEN Locale = "en"

	// Default is the language of a request without a usable Accept-Language and
	// of every background push, which has no request at all.
	Default = LocaleID
)

type contextKey struct{}

// WithLocale stores the resolved locale on a request context.
func WithLocale(ctx context.Context, locale Locale) context.Context {
	return context.WithValue(ctx, contextKey{}, locale)
}

// FromContext returns the locale on the context, or Default when there is none.
// Background jobs pass a bare context and therefore render in Default.
func FromContext(ctx context.Context) Locale {
	if ctx == nil {
		return Default
	}

	if locale, ok := ctx.Value(contextKey{}).(Locale); ok && locale != "" {
		return locale
	}

	return Default
}

// Resolve maps an Accept-Language header to a supported locale. Tags are ordered
// by q-value, the primary subtag decides, and anything unrecognised, absent or
// malformed falls back to Default.
func Resolve(header string) Locale {
	locale, ok := ResolveStrict(header)
	if !ok {
		return Default
	}

	return locale
}

// ResolveStrict is Resolve when the caller must know whether the header actually
// named a supported language. A response for an authenticated reader uses the
// user's stored language only when the header had nothing usable.
func ResolveStrict(header string) (Locale, bool) {
	header = strings.TrimSpace(header)
	if header == "" {
		return "", false
	}

	// Fast path for the two values the app itself sends.
	if len(header) == 2 {
		switch {
		case header[0] == 'e' || header[0] == 'E':
			if header[1] == 'n' || header[1] == 'N' {
				return LocaleEN, true
			}

		case header[0] == 'i' || header[0] == 'I':
			if header[1] == 'd' || header[1] == 'D' {
				return LocaleID, true
			}
		}
	}

	type candidate struct {
		locale Locale
		q      float64
	}

	candidates := make([]candidate, 0, 2)
	for _, part := range strings.Split(header, ",") {
		tag, q := parseTag(part)
		if tag == "" || q <= 0 {
			continue
		}

		locale, ok := localeForTag(tag)
		if !ok {
			continue
		}

		candidates = append(candidates, candidate{locale: locale, q: q})
	}

	if len(candidates) == 0 {
		return "", false
	}

	best := candidates[0]
	for _, current := range candidates[1:] {
		if current.q > best.q {
			best = current
		}
	}

	return best.locale, true
}

// ResolveForUser is the synchronous-response order: the current device language
// first, then the reader's stored preference, then Default. An anonymous request
// has no stored preference and ends at Default.
func ResolveForUser(header, userLanguage string) Locale {
	if locale, ok := ResolveStrict(header); ok {
		return locale
	}

	return ResolveForPush(userLanguage)
}

// ResolveForPush is the push order: there is no request header, so the stored
// preference decides, then Default. A value that is not id/en (legacy or manual
// data) falls back instead of failing the send.
func ResolveForPush(userLanguage string) Locale {
	switch strings.ToLower(strings.TrimSpace(userLanguage)) {
	case string(LocaleEN):
		return LocaleEN
	case string(LocaleID):
		return LocaleID
	default:
		return Default
	}
}

// UserLanguageReader supplies the language stored in user_settings. Domains that
// render push text depend on this small port rather than on the settings domain.
type UserLanguageReader interface {
	UserLanguage(ctx context.Context, userID string) (string, bool)
}

// parseTag splits "en-US;q=0.9" into "en-US" and 0.9. A tag without a q-value
// weighs 1; a broken q-value drops the tag rather than guessing.
func parseTag(part string) (string, float64) {
	part = strings.TrimSpace(part)
	if part == "" {
		return "", 0
	}

	segments := strings.Split(part, ";")
	tag := strings.TrimSpace(segments[0])
	q := 1.0

	for _, param := range segments[1:] {
		param = strings.TrimSpace(param)
		if !strings.HasPrefix(param, "q=") {
			continue
		}

		parsed, err := strconv.ParseFloat(strings.TrimPrefix(param, "q="), 64)
		if err != nil {
			return "", 0
		}

		q = parsed
	}

	return tag, q
}

// localeForTag matches the primary subtag: en-US and en-GB are English, id-ID
// is Indonesian, and the legacy "in" code is Indonesian too.
func localeForTag(tag string) (Locale, bool) {
	primary, _, _ := strings.Cut(tag, "-")
	primary = strings.ToLower(strings.TrimSpace(primary))

	switch primary {
	case "en":
		return LocaleEN, true
	case "id", "in":
		return LocaleID, true
	default:
		return "", false
	}
}

// T returns the template for key in locale, falling back to Default, then to an
// empty string — never the raw key. With args it formats through fmt.Sprintf, so
// placeholders are positional and one template cannot leak into another.
func T(locale Locale, key string, args ...any) string {
	text := lookup(locale, key)
	if text == "" && locale != Default {
		text = lookup(Default, key)
	}

	if text == "" || len(args) == 0 {
		return text
	}

	return fmt.Sprintf(text, args...)
}

// TextOr returns the translated key, or fallback when the catalogue has no entry
// for it. Use it where the caller already has a sensible default, such as an
// apperror message.
func TextOr(locale Locale, key, fallback string, args ...any) string {
	if text := T(locale, key, args...); text != "" {
		return text
	}

	return fallback
}

// Error returns the translated message for an error code, or fallback when the
// code is not in the catalogue.
func Error(locale Locale, code, fallback string) string {
	return TextOr(locale, "error."+code, fallback)
}

// AllStrings returns every template whose key starts with prefix in the Default
// locale. It exists for the wording lint, not for runtime.
func AllStrings(prefix string) []string {
	return allStrings(Default, prefix)
}
