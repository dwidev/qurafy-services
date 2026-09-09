package middleware

import (
	"fmt"
	"net/http"
	"time"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	redispkg "qurafy-services/pkg/redis"
)

func RateLimit(store redispkg.Store, limit int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if store == nil {
				next.ServeHTTP(w, r)
				return
			}

			identifier := UserID(r.Context())
			if identifier == "" {
				identifier = r.RemoteAddr
			}

			key := fmt.Sprintf("ratelimit:%s:%s", r.URL.Path, identifier)
			count, err := store.Incr(r.Context(), key, window)
			if err != nil {
				// On Redis error, fail open to avoid blocking legitimate users
				next.ServeHTTP(w, r)
				return
			}

			if count > int64(limit) {
				httpresponse.AppError(w, apperror.New("TOO_MANY_REQUESTS", "rate limit exceeded, please try again later", http.StatusTooManyRequests))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
