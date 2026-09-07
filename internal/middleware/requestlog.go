package middleware

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5/middleware"
)

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)

			duration := time.Since(started)
			status := ww.Status()
			reqID := middleware.GetReqID(r.Context())
			userID := UserID(r.Context())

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
			if r.URL.RawQuery != "" {
				attrs = append(attrs, "query", r.URL.RawQuery)
			}

			switch {
			case status >= 500:
				logger.ErrorContext(r.Context(), "http request completed with server error", attrs...)
			case status >= 400:
				logger.WarnContext(r.Context(), "http request completed with client error", attrs...)
			default:
				logger.InfoContext(r.Context(), "http request completed", attrs...)
			}
		})
	}
}
