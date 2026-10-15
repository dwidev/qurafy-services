package middleware

import (
	"net/http"
	"strings"
	"time"

	"qurafy-services/pkg/timeutil"
)

func Timezone(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tzHeader := strings.TrimSpace(r.Header.Get("X-Timezone"))
		if tzHeader == "" {
			tzHeader = strings.TrimSpace(r.Header.Get("Time-Zone"))
		}

		var loc *time.Location
		if tzHeader != "" {
			if loaded, err := time.LoadLocation(tzHeader); err == nil {
				loc = loaded
			}
		}

		if loc == nil {
			loc = timeutil.DefaultLocation()
		}

		ctx := timeutil.WithLocation(r.Context(), loc)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
