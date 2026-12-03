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
