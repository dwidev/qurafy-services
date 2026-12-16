package middleware

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5/middleware"

	"qurafy-services/pkg/requestctx"
)

// maxLoggedBodyBytes bounds how much of a request body is copied into the
// access log. Bodies here are small JSON documents, so most fit; the cap keeps
// a large upload from turning one log line into a megabyte.
const maxLoggedBodyBytes = 8 << 10 // 8 KiB

// sensitiveKeys is matched on a normalised key (lowercase, separators removed)
// so refreshToken, id_token, X-Api-Key, and api_key are all caught without
// listing every spelling.
var sensitiveKeys = []string{
	"password", "passcode", "token", "secret", "authorization",
	"apikey", "credential", "signature", "otp",
}

const maxLoggedFieldRunes = 512

func sensitiveKey(key string) bool {
	normalised := strings.ToLower(key)
	normalised = strings.NewReplacer("_", "", "-", "", " ", "").Replace(normalised)

	for _, part := range sensitiveKeys {
		if strings.Contains(normalised, part) {
			return true
		}
	}

	return false
}

// sanitizeValues walks decoded JSON and replaces the value of any sensitive key,
// then caps every remaining text field. Key names are kept so a reader still
// sees that a token was sent, never what it was.
func sanitizeValues(value any) any {
	switch typed := value.(type) {
	case map[string]any:
		for key, inner := range typed {
			if sensitiveKey(key) {
				typed[key] = "[REDACTED]"
				continue
			}
			typed[key] = sanitizeValues(inner)
		}

		return typed
	case []any:
		for i, inner := range typed {
			typed[i] = sanitizeValues(inner)
		}

		return typed
	case string:
		return truncateLogString(typed)
	default:
		return value
	}
}

func truncateLogString(value string) string {
	if utf8.RuneCountInString(value) <= maxLoggedFieldRunes {
		return value
	}

	return string([]rune(value)[:maxLoggedFieldRunes]) + "…"
}

type loggedBody struct {
	value     any
	truncated bool
	invalid   bool
	bodyType  string
}

// bodyForLog reads a copy of a JSON request body, restores it for the handler,
// and returns the sanitised value. It reads through an explicit cap because it
// runs outside LimitBody, and it only handles JSON: a form or multipart body
// cannot be redacted reliably by key.
//
// A body larger than the cap is not logged at all: the prefix alone is not
// valid JSON, and logging it raw would bypass redaction. It is still marked as
// truncated and invalid.
func bodyForLog(r *http.Request) loggedBody {
	if r.Body == nil || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return loggedBody{}
	}

	if isPrivateRequestPath(r.URL.Path) {
		return loggedBody{}
	}

	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType == "" {
		return loggedBody{bodyType: "unknown"}
	}

	if mediaType != "application/json" && !strings.HasSuffix(mediaType, "+json") {
		return loggedBody{bodyType: mediaType}
	}

	original := r.Body
	read, err := io.ReadAll(io.LimitReader(original, maxLoggedBodyBytes+1))
	r.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(read), original), original}
	if err != nil || len(read) == 0 {
		return loggedBody{}
	}

	if len(read) > maxLoggedBodyBytes {
		return loggedBody{truncated: true, invalid: true}
	}

	var decoded any
	if err := json.Unmarshal(read, &decoded); err != nil {
		return loggedBody{invalid: true}
	}

	return loggedBody{value: sanitizeValues(decoded)}
}

// queryValues logs the parameter names AND values for a non-GET request, with
// the same redaction as the body. GET keeps names only (queryKeys).
func queryValues(rawQuery string) map[string]any {
	if rawQuery == "" {
		return nil
	}

	parsed, err := url.ParseQuery(rawQuery)
	if err != nil {
		return nil
	}

	values := make(map[string]any, len(parsed))
	for key, entries := range parsed {
		if sensitiveKey(key) {
			values[key] = "[REDACTED]"
			continue
		}

		cleaned := make([]string, len(entries))
		for i, entry := range entries {
			cleaned[i] = truncateLogString(entry)
		}

		if len(cleaned) == 1 {
			values[key] = cleaned[0]
			continue
		}

		values[key] = cleaned
	}

	return values
}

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

// isPrivateRequestPath reports routes whose payload can carry menstrual-cycle
// dates: the haid tracker and the excluded-days range endpoint (the app may
// submit the same dates there). Their bodies and query values are never logged.
func isPrivateRequestPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/me/haid") || strings.Contains(path, "/excluded-days")
}

func RequestLogger(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			started := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			// The holder lives in the outer request context; auth fills it deeper
			// in the chain, and this logger reads it after the handler returns.
			r = r.WithContext(requestctx.WithHolder(r.Context()))

			privatePath := isPrivateRequestPath(r.URL.Path)
			body := bodyForLog(r)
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
			// GET keeps names only. A mutating request logs values too, because
			// the question is usually what was actually sent; redaction below keeps
			// secrets out.
			// Health data never reaches the access log, neither as a body nor as
			// query values: a period date in a log line is a privacy leak.
			if !privatePath {
				if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
					if keys := queryKeys(r.URL.RawQuery); len(keys) > 0 {
						attrs = append(attrs, "query_keys", keys)
					}
				} else if query := queryValues(r.URL.RawQuery); len(query) > 0 {
					attrs = append(attrs, "query", query)
				}
			}
			// Path parameters are not logged separately: they are already part of
			// path (e.g. /api/v1/groups/{groupId} is logged expanded).
			if body.value != nil {
				attrs = append(attrs, "body", body.value)
			}
			if body.truncated {
				attrs = append(attrs, "bodyTruncated", true)
			}
			if body.invalid {
				attrs = append(attrs, "invalidJson", true)
			}
			if body.bodyType != "" {
				attrs = append(attrs, "bodyType", body.bodyType)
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
