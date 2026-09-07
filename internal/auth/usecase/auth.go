package usecase

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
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
}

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
}

func New(users repository.UserRepository, refresh repository.AuthRepository, identity IdentityVerifier, blacklist redis.Store, secret string, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{users: users, refresh: refresh, identity: identity, blacklist: blacklist, secret: []byte(secret), accessTTL: accessTTL, refreshTTL: refreshTTL}
}

func (s *Service) GoogleLogin(ctx context.Context, idToken string) (entity.AuthResponse, error) {
	identity, err := s.identity.Verify(ctx, idToken)
	if err != nil {
		return entity.AuthResponse{}, err
	}

	user, err := s.users.FindByFirebaseUID(ctx, identity.FirebaseUID)
	if err != nil {
		user, err = s.users.Create(ctx, entity.User{ID: uuid.NewString(), FirebaseUID: identity.FirebaseUID, Name: identity.Name, Email: identity.Email, Image: stringPtr(identity.Image)})
		if err != nil {
			return entity.AuthResponse{}, fmt.Errorf("create user: %w", err)
		}
	}
	pair, err := s.issue(ctx, user)
	if err != nil {
		return entity.AuthResponse{}, err
	}
	return entity.AuthResponse{
		AccessToken:  pair.AccessToken,
		RefreshToken: pair.RefreshToken,
		ExpiresIn:    pair.ExpiresIn,
		User:         user,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, raw string) (entity.TokenPair, error) {
	hash := hashToken(raw)
	stored, err := s.refresh.FindForUpdate(ctx, hash)
	if err != nil || stored.RevokedAt != nil || !stored.ExpiresAt.After(time.Now()) {
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}
	user, err := s.users.FindByID(ctx, stored.UserID)
	if err != nil {
		return entity.TokenPair{}, apperror.ErrInvalidRefreshToken
	}
	pair, next, err := s.issueWithRefresh(ctx, user)
	if err != nil {
		return entity.TokenPair{}, err
	}
	if err := s.refresh.Rotate(ctx, stored.ID, next); err != nil {
		return entity.TokenPair{}, fmt.Errorf("rotate refresh token: %w", err)
	}
	return pair, nil
}

func (s *Service) Logout(ctx context.Context, userID, refreshRaw, accessRaw string) error {
	claims, err := s.parse(ctx, accessRaw)
	if err != nil {
		return err
	}

	if claims.UserID != userID {
		return apperror.ErrUserMismatch
	}

	if refreshRaw != "" {
		if err := s.refresh.Revoke(ctx, hashToken(refreshRaw)); err != nil {
			return apperror.Wrap(apperror.ErrLogoutFailed, err)
		}
	}

	remaining := time.Until(claims.ExpiresAt.Time)
	if remaining > 0 {
		if err := s.blacklist.Set(ctx, "auth:blacklist:"+claims.ID, "1", remaining); err != nil {
			return apperror.Wrap(apperror.ErrLogoutFailed, err)
		}
	}

	return nil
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
	claims := Claims{UserID: user.ID, Email: user.Email, Issuer: "qurafy", Subject: user.ID, ID: accessID, IssuedAt: jwt.NewNumericDate(now), ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL))}
	access, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return entity.TokenPair{}, entity.RefreshToken{}, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return entity.TokenPair{}, entity.RefreshToken{}, err
	}
	refreshRaw := base64.RawURLEncoding.EncodeToString(raw)
	return entity.TokenPair{AccessToken: access, RefreshToken: refreshRaw, ExpiresIn: int64(s.accessTTL.Seconds())}, entity.RefreshToken{ID: uuid.NewString(), UserID: user.ID, Hash: hashToken(refreshRaw), ExpiresAt: now.Add(s.refreshTTL)}, nil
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
	})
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
