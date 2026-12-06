package middleware

import (
	"log/slog"
	"net/http"
	"net/url"
	"sort"
	"time"

	"github.com/go-chi/chi/v5/middleware"

	"qurafy-services/pkg/requestctx"
)

// queryKeys returns the sorted, de-duplicated parameter names in a raw query,
// with the values dropped. A query that does not parse yields nil rather than
// falling back to the raw string, so an unparseable value cannot leak through.
func queryKeys(rawQuery string) []string {
	if rawQuery == "" {
		return nil
	}

	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil
	}

	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}

	sort.Strings(keys)

	return keys
}

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			// The holder lives in the outer request context; auth fills it deeper
			// in the chain, and this logger reads it after the handler returns.
			r = r.WithContext(requestctx.WithHolder(r.Context()))
			next.ServeHTTP(ww, r)

			duration := time.Since(started)
			status := ww.Status()
			reqID := middleware.GetReqID(r.Context())
			userID := requestctx.UserID(r.Context())
			if userID == "" {
				userID = UserID(r.Context())
			}

			attrs := []any{
				"request_id", reqID,
				"method", r.Method,
				"path", r.URL.Path,
				"status", status,
				"bytes", ww.BytesWritten(),
				"duration_ms", duration.Milliseconds(),
			}

			if userID != "" {
				attrs = append(attrs, "user_id", userID)
			}
			// Only the query keys are logged, never their values. No endpoint
			// takes a secret in the query string today, but logging the raw query
			// is a footgun: a future ?token= or ?code= would land in the access
			// log verbatim. The keys still tell a reader which filters were used.
			if keys := queryKeys(r.URL.RawQuery); len(keys) > 0 {
				attrs = append(attrs, "query_keys", keys)
			}

			switch {
			case status >= 500:
				logger.ErrorContext(r.Context(), "http request failed", attrs...)
			case status >= 400:
				logger.WarnContext(r.Context(), "http request rejected", attrs...)
			default:
				logger.InfoContext(r.Context(), "http request completed", attrs...)
			}
		})
	}
}
