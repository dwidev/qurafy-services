package middleware

import (
	"context"
	"net/http"
	"strings"

	"qurafy-services/internal/auth/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/requestctx"
)

type contextKey struct{}

type Principal struct {
	UserID string
	Email  string
}

func PrincipalFromContext(ctx context.Context) (Principal, bool) {
	principal, ok := ctx.Value(contextKey{}).(Principal)
	return principal, ok && principal.UserID != ""
}

func UserID(ctx context.Context) string {
	principal, ok := PrincipalFromContext(ctx)
	if !ok {
		return ""
	}
	return principal.UserID
}

// WithPrincipal returns a context carrying the given principal. It exists so
// tests can exercise handlers that read the authenticated user without standing
// up the JWT middleware; production wiring always sets the principal through
// JWTAuth.
func WithPrincipal(ctx context.Context, principal Principal) context.Context {
	return context.WithValue(ctx, contextKey{}, principal)
}

func JWTAuth(auth *usecase.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, ok := bearerToken(r.Header.Get("Authorization"))
			if !ok {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrUnauthorized, "Bearer token is required"), r.Context())
				return
			}
			claims, err := auth.ParseAccessToken(r.Context(), raw)
			if err != nil {
				httpresponse.AppError(w, err, r.Context())
				return
			}
			principal := Principal{UserID: claims.UserID, Email: claims.Email}
			ctx := context.WithValue(r.Context(), contextKey{}, principal)
			ctx = requestctx.WithUserID(ctx, claims.UserID)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func bearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}
