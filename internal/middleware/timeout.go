package middleware

import (
	"net/http"
	"time"
)

// RequestTimeout is the ceiling for one request. It exists because the waits in
// this service are not all self-bounded: a saturated pool waits in pool.Acquire
// and the server-level WriteTimeout (30 s) is the only thing that would stop it.
// Ten seconds is far above any observed handler (the slowest in a six-hour sample
// was 52 ms) and far below the point where a client has already given up.
const RequestTimeout = 10 * time.Second

const timeoutBody = `{"code":"503","message":"request timeout"}`

// Timeout stops a handler from holding a request past limit. The body is written
// as the same JSON envelope as every other response. Handlers themselves get a
// context deadline too, so a query that honours it is cancelled rather than left
// running after the client is gone.
func Timeout(limit time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		timeout := http.TimeoutHandler(next, limit, timeoutBody)

		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// http.TimeoutHandler writes a body with no content type on deadline;
			// setting it here keeps the timeout response shaped like the rest of the
			// API. A handler that sets its own type overwrites this one.
			w.Header().Set("Content-Type", "application/json")
			timeout.ServeHTTP(w, r)
		})
	}
}
