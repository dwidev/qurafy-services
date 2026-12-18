package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"qurafy-services/internal/auth/entity"
	"qurafy-services/internal/auth/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/redis"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

type IdentityVerifier interface {
	Verify(context.Context, string) (entity.FirebaseIdentity, error)
	DeleteUser(context.Context, string) error
}

const (
	jwtIssuer   = "qurafy"
	jwtAudience = "qurafy-api"
)

type Claims struct {
	UserID string `json:"user_id"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

type Service struct {
	users      repository.UserRepository
	refresh    repository.AuthRepository
	identity   IdentityVerifier
	blacklist  redis.Store
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	logger     *slog.Logger
}

func New(
	users repository.UserRepository,
	refresh repository.AuthRepository,
	identity IdentityVerifier,
	blacklist redis.Store,
	secret string,
	accessTTL, refreshTTL time.Duration,
) *Service {
	return &Service{
		users:      users,
		refresh:    refresh,
		identity:   identity,
		blacklist:  blacklist,
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		logger:     slog.Default(),
	}
}

func (s *Service) WithLogger(logger *slog.Logger) *Service {
	s.logger = logger
	return s
}

func (s *Service) ParseAccessToken(ctx context.Context, raw string) (Claims, error) {
	return s.parse(ctx, raw)
}

func (s *Service) issue(ctx context.Context, user entity.User) (entity.TokenPair, error) {
	pair, token, err := s.issueWithRefresh(ctx, user)
	if err != nil {
		return entity.TokenPair{}, err
	}

	if err := s.refresh.Create(ctx, token); err != nil {
		return entity.TokenPair{}, fmt.Errorf("store refresh token: %w", err)
	}

	return pair, nil
}

func (s *Service) issueWithRefresh(_ context.Context, user entity.User) (entity.TokenPair, entity.RefreshToken, error) {
	now := time.Now()
	accessID := uuid.NewString()

	claims := Claims{
		UserID: user.ID,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    jwtIssuer,
			Subject:   user.ID,
			Audience:  jwt.ClaimStrings{jwtAudience},
			ID:        accessID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
		},
	}

	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return entity.TokenPair{}, entity.RefreshToken{}, err
	}

	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return entity.TokenPair{}, entity.RefreshToken{}, err
	}

	refreshRaw := base64.RawURLEncoding.EncodeToString(raw)

	tokenID := uuid.NewString()
	return entity.TokenPair{
		AccessToken:  access,
		RefreshToken: refreshRaw,
		ExpiresIn:    int64(s.accessTTL.Seconds()),
	}, entity.RefreshToken{
		ID:        tokenID,
		UserID:    user.ID,
		Hash:      hashToken(refreshRaw),
		FamilyID:  tokenID,
		ExpiresAt: now.Add(s.refreshTTL),
	}, nil
}

func (s *Service) parse(ctx context.Context, raw string) (Claims, error) {
	if strings.TrimSpace(raw) == "" {
		return Claims{}, apperror.ErrAccessTokenRequired
	}

	var claims Claims
	token, err := jwt.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, apperror.ErrAccessTokenInvalid
		}
		return s.secret, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(jwtIssuer),
		jwt.WithAudience(jwtAudience),
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return Claims{}, apperror.ErrAccessTokenExpired
		}
		return Claims{}, apperror.ErrAccessTokenInvalid
	}

	if !token.Valid {
		return Claims{}, apperror.ErrAccessTokenInvalid
	}

	ok, err := s.blacklist.Exists(ctx, "auth:blacklist:"+claims.ID)
	if err != nil || ok {
		return Claims{}, apperror.ErrTokenRevoked
	}

	return claims, nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func stringPtr(v string) *string {
	if strings.TrimSpace(v) == "" {
		return nil
	}
	return &v
}
