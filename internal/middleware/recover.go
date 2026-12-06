package middleware

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"

	"github.com/go-chi/chi/v5/middleware"
)

func Recoverer(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if recovered := recover(); recovered != nil {
					logger.ErrorContext(r.Context(), "panic recovered",
						"request_id", middleware.GetReqID(r.Context()),
						"method", r.Method,
						"path", r.URL.Path,
						"panic", recovered,
						"stack", string(debug.Stack()),
					)
					httpresponse.AppError(w, apperror.ErrInternal, r.Context())
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
