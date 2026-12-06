package middleware

import (
	"net/http"

	"qurafy-services/pkg/i18n"
)

// Language resolves the reader's language once per request from Accept-Language.
// It puts the locale on the context for handlers and usecases, and mirrors it in
// Content-Language so the central error responder can localise a message without
// every handler passing the request down.
func Language(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		locale := i18n.Resolve(r.Header.Get("Accept-Language"))
		w.Header().Set("Content-Language", string(locale))

		ctx := i18n.WithLocale(r.Context(), locale)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// LanguageForUser completes the synchronous locale order for an authenticated
// request: Accept-Language first, then the reader's stored user_settings.language.
// It must run after authentication; a request without a usable header and without
// a principal keeps the middleware's default.
//
// The stored language is read only when the header had nothing usable, so the
// normal app request (which always sends the header) costs no extra query.
func LanguageForUser(reader i18n.UserLanguageReader, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := i18n.ResolveStrict(r.Header.Get("Accept-Language")); ok || reader == nil {
			next.ServeHTTP(w, r)
			return
		}

		userID := UserID(r.Context())
		if userID == "" {
			next.ServeHTTP(w, r)
			return
		}

		language, ok := reader.UserLanguage(r.Context(), userID)
		if !ok {
			next.ServeHTTP(w, r)
			return
		}

		locale := i18n.ResolveForUser("", language)
		w.Header().Set("Content-Language", string(locale))

		ctx := i18n.WithLocale(r.Context(), locale)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
