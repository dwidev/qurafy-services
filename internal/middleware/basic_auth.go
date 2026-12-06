package middleware

import (
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"strings"

	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

func BasicAuth(expectedUser, expectedPassword string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, pass, ok := parseAppCredentials(r)
			if !ok || subtle.ConstantTimeCompare([]byte(user), []byte(expectedUser)) != 1 || subtle.ConstantTimeCompare([]byte(pass), []byte(expectedPassword)) != 1 {
				httpresponse.AppError(w, apperror.New("UNAUTHORIZED", "invalid API security credentials", http.StatusUnauthorized), r.Context())
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func parseAppCredentials(r *http.Request) (string, string, bool) {
	// 1. First check dedicated custom headers X-App-Key & X-App-Secret (no header collision)
	appKey := strings.TrimSpace(r.Header.Get("X-App-Key"))
	appSecret := strings.TrimSpace(r.Header.Get("X-App-Secret"))
	if appKey != "" && appSecret != "" {
		return appKey, appSecret, true
	}

	// 2. Second check X-Basic-Auth custom header (base64 encoded user:password)
	customBasic := strings.TrimSpace(r.Header.Get("X-Basic-Auth"))
	if customBasic != "" {
		return parseBasicHeader(customBasic)
	}

	// 3. Fallback to standard BasicAuth if Authorization starts with Basic (for endpoints without Bearer JWT)
	authHeader := r.Header.Get("Authorization")
	if strings.HasPrefix(authHeader, "Basic ") {
		return r.BasicAuth()
	}

	return "", "", false
}

func parseBasicHeader(headerVal string) (string, string, bool) {
	payload := strings.TrimPrefix(headerVal, "Basic ")
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", "", false
	}
	parts := strings.SplitN(string(decoded), ":", 2)
	if len(parts) != 2 {
		return "", "", false
	}
	return parts[0], parts[1], true
}
