package middleware

import "net/http"

// MaxBodyBytes is the ceiling every request body is read through. The API takes
// small JSON documents -- a reading reflection, a purchase proof, a device
// token -- so a megabyte is generous while still bounding what one request can
// allocate. Without it a single large or slow body forces the server to buffer
// an unbounded amount into memory per connection.
const MaxBodyBytes int64 = 1 << 20 // 1 MiB

// LimitBody caps the request body at MaxBodyBytes by wrapping it in an
// http.MaxBytesReader. The wrapper is installed globally rather than at each
// decode site so a new handler cannot forget it: the earlier pattern left the
// limit on exactly one handler (the webhook) and off every other, which is the
// kind of gap a reviewer does not notice.
//
// A body that exceeds the limit makes the reader return an error the handler
// surfaces as a normal 400, because the handlers already treat a decode failure
// as invalid input. The response writer is passed through so MaxBytesReader can
// close the connection when it rejects the body.
func LimitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
		}

		next.ServeHTTP(w, r)
	})
}
