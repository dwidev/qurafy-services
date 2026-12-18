package usecase

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"qurafy-services/internal/auth/entity"
	authrepo "qurafy-services/internal/auth/repository"
	"qurafy-services/pkg/apperror"
)

type mockUserRepo struct {
	findByFirebaseUIDFn func(ctx context.Context, uid string) (entity.User, error)
	findByIDFn          func(ctx context.Context, id string) (entity.User, error)
	createFn            func(ctx context.Context, u entity.User) (entity.User, error)
	deleteByIDFn        func(ctx context.Context, id string) error
}

func (m *mockUserRepo) FindByFirebaseUID(ctx context.Context, uid string) (entity.User, error) {
	if m.findByFirebaseUIDFn != nil {
		return m.findByFirebaseUIDFn(ctx, uid)
	}
	return entity.User{}, sql.ErrNoRows
}

func (m *mockUserRepo) FindByID(ctx context.Context, id string) (entity.User, error) {
	if m.findByIDFn != nil {
		return m.findByIDFn(ctx, id)
	}
	return entity.User{}, sql.ErrNoRows
}

func (m *mockUserRepo) Create(ctx context.Context, u entity.User) (entity.User, error) {
	if m.createFn != nil {
		return m.createFn(ctx, u)
	}
	return u, nil
}

func (m *mockUserRepo) DeleteByID(ctx context.Context, id string) error {
	if m.deleteByIDFn != nil {
		return m.deleteByIDFn(ctx, id)
	}
	return nil
}

type mockAuthRepo struct {
	createFn           func(ctx context.Context, token entity.RefreshToken) error
	findForUpdateFn    func(ctx context.Context, hash string) (entity.RefreshToken, error)
	rotateFn           func(ctx context.Context, oldID string, next entity.RefreshToken) error
	revokeFn           func(ctx context.Context, userID, hash string) error
	revokeAllForUserFn func(ctx context.Context, userID string) error
	revokeFamilyFn     func(ctx context.Context, familyID string) error
}

func (m *mockAuthRepo) Create(ctx context.Context, token entity.RefreshToken) error {
	if m.createFn != nil {
		return m.createFn(ctx, token)
	}
	return nil
}

func (m *mockAuthRepo) FindForUpdate(ctx context.Context, hash string) (entity.RefreshToken, error) {
	if m.findForUpdateFn != nil {
		return m.findForUpdateFn(ctx, hash)
	}
	return entity.RefreshToken{}, sql.ErrNoRows
}

func (m *mockAuthRepo) Rotate(ctx context.Context, oldID string, next entity.RefreshToken) error {
	if m.rotateFn != nil {
		return m.rotateFn(ctx, oldID, next)
	}
	return nil
}

func (m *mockAuthRepo) Revoke(ctx context.Context, userID, hash string) error {
	if m.revokeFn != nil {
		return m.revokeFn(ctx, userID, hash)
	}
	return nil
}

func (m *mockAuthRepo) RevokeAllForUser(ctx context.Context, userID string) error {
	if m.revokeAllForUserFn != nil {
		return m.revokeAllForUserFn(ctx, userID)
	}
	return nil
}

func (m *mockAuthRepo) RevokeFamily(ctx context.Context, familyID string) error {
	if m.revokeFamilyFn != nil {
		return m.revokeFamilyFn(ctx, familyID)
	}
	return nil
}

type mockIdentityVerifier struct {
	verifyFn     func(ctx context.Context, token string) (entity.FirebaseIdentity, error)
	deleteUserFn func(ctx context.Context, uid string) error
}

func (m *mockIdentityVerifier) Verify(ctx context.Context, token string) (entity.FirebaseIdentity, error) {
	if m.verifyFn != nil {
		return m.verifyFn(ctx, token)
	}
	return entity.FirebaseIdentity{
		FirebaseUID: "firebase-uid-1",
		Email:       "test@example.com",
		Name:        "Test User",
	}, nil
}

func (m *mockIdentityVerifier) DeleteUser(ctx context.Context, uid string) error {
	if m.deleteUserFn != nil {
		return m.deleteUserFn(ctx, uid)
	}
	return nil
}

type mockRedisStore struct {
	store map[string]string
}

func newMockRedis() *mockRedisStore {
	return &mockRedisStore{store: make(map[string]string)}
}

func (m *mockRedisStore) Ping(ctx context.Context) error { return nil }

func (m *mockRedisStore) Get(ctx context.Context, key string) (string, bool, error) {
	v, ok := m.store[key]
	return v, ok, nil
}

func (m *mockRedisStore) Set(ctx context.Context, key string, val any, exp time.Duration) error {
	m.store[key] = "1"
	return nil
}

func (m *mockRedisStore) Exists(ctx context.Context, key string) (bool, error) {
	_, ok := m.store[key]
	return ok, nil
}

func (m *mockRedisStore) Incr(ctx context.Context, key string, exp time.Duration) (int64, error) {
	return 1, nil
}

func TestGoogleLogin_Success(t *testing.T) {
	userRepo := &mockUserRepo{
		findByFirebaseUIDFn: func(ctx context.Context, uid string) (entity.User, error) {
			return entity.User{ID: "user-1", FirebaseUID: uid, Email: "test@example.com", Name: "Test User"}, nil
		},
	}
	authRepo := &mockAuthRepo{}
	verifier := &mockIdentityVerifier{}
	redisStore := newMockRedis()

	svc := New(userRepo, authRepo, verifier, redisStore, "supersecretjwtkey1234567890123456", 15*time.Minute, 30*24*time.Hour)

	resp, err := svc.GoogleLogin(context.Background(), "valid-firebase-id-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if resp.AccessToken == "" {
		t.Error("expected access token to not be empty")
	}

	if resp.RefreshToken == "" {
		t.Error("expected refresh token to not be empty")
	}

	if resp.User.ID != "user-1" {
		t.Errorf("expected user ID 'user-1', got '%s'", resp.User.ID)
	}
}

func TestRefresh_SuccessRotation(t *testing.T) {
	user := entity.User{ID: "user-1", Email: "test@example.com", Name: "Test User"}
	storedToken := entity.RefreshToken{
		ID:        "rt-id",
		UserID:    "user-1",
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}

	userRepo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.User, error) {
			return user, nil
		},
	}

	var rotatedOldID string
	authRepo := &mockAuthRepo{
		findForUpdateFn: func(ctx context.Context, hash string) (entity.RefreshToken, error) {
			return storedToken, nil
		},
		rotateFn: func(ctx context.Context, oldID string, next entity.RefreshToken) error {
			rotatedOldID = oldID
			return nil
		},
	}

	svc := New(userRepo, authRepo, nil, newMockRedis(), "supersecretjwtkey1234567890123456", 15*time.Minute, 30*24*time.Hour)

	pair, err := svc.Refresh(context.Background(), "raw-refresh-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if pair.AccessToken == "" || pair.RefreshToken == "" {
		t.Error("expected pair tokens to not be empty")
	}

	if rotatedOldID != "rt-id" {
		t.Errorf("expected rotatedOldID 'rt-id', got '%s'", rotatedOldID)
	}
}

func TestLogout_BlacklistsAccessToken(t *testing.T) {
	redisStore := newMockRedis()
	var revokedHash string
	authRepo := &mockAuthRepo{
		revokeFn: func(ctx context.Context, userID, hash string) error {
			revokedHash = hash
			return nil
		},
	}

	svc := New(&mockUserRepo{}, authRepo, nil, redisStore, "supersecretjwtkey1234567890123456", 15*time.Minute, 30*24*time.Hour)

	pair, _, err := svc.issueWithRefresh(context.Background(), entity.User{ID: "user-1", Email: "test@example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	err = svc.Logout(context.Background(), "user-1", pair.RefreshToken, pair.AccessToken)
	if err != nil {
		t.Fatalf("unexpected error on logout: %v", err)
	}

	if revokedHash == "" {
		t.Error("expected refresh token to be revoked")
	}

	// Verify accessToken is now rejected
	_, parseErr := svc.ParseAccessToken(context.Background(), pair.AccessToken)
	if parseErr == nil {
		t.Error("expected parse error on blacklisted token, got nil")
	}
}

func TestDeleteAccount_RemovesUserAndRevokesSession(t *testing.T) {
	var deletedID, deletedFirebaseUID string
	userRepo := &mockUserRepo{
		findByIDFn: func(ctx context.Context, id string) (entity.User, error) {
			return entity.User{ID: id, FirebaseUID: "firebase-uid-1", Email: "test@example.com"}, nil
		},
		deleteByIDFn: func(ctx context.Context, id string) error {
			deletedID = id
			return nil
		},
	}
	verifier := &mockIdentityVerifier{
		deleteUserFn: func(ctx context.Context, uid string) error {
			deletedFirebaseUID = uid
			return nil
		},
	}

	svc := New(userRepo, &mockAuthRepo{}, verifier, newMockRedis(), "supersecretjwtkey1234567890123456", 15*time.Minute, 30*24*time.Hour)

	pair, _, err := svc.issueWithRefresh(context.Background(), entity.User{ID: "user-1", Email: "test@example.com"})
	if err != nil {
		t.Fatalf("issue tokens: %v", err)
	}

	if err := svc.DeleteAccount(context.Background(), "user-1", pair.AccessToken); err != nil {
		t.Fatalf("unexpected error on delete account: %v", err)
	}

	if deletedID != "user-1" {
		t.Errorf("expected user row to be deleted, got %q", deletedID)
	}

	if deletedFirebaseUID != "firebase-uid-1" {
		t.Errorf("expected firebase user to be deleted, got %q", deletedFirebaseUID)
	}

	if _, parseErr := svc.ParseAccessToken(context.Background(), pair.AccessToken); parseErr == nil {
		t.Error("expected access token rejected after account deletion, got nil")
	}
}

func (m *mockRedisStore) Del(ctx context.Context, keys ...string) error {
	for _, k := range keys {
		delete(m.store, k)
	}
	return nil
}

func (m *mockRedisStore) DelPattern(ctx context.Context, pattern string) error {
	return nil
}

func TestParseAccessToken_RequiresIssuerAndAudience(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	svc := New(&mockUserRepo{}, &mockAuthRepo{}, nil, newMockRedis(), secret, 15*time.Minute, 30*24*time.Hour)

	pair, _, err := svc.issueWithRefresh(context.Background(), entity.User{ID: "user-1", Email: "u@example.com"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	claims, err := svc.ParseAccessToken(context.Background(), pair.AccessToken)
	if err != nil {
		t.Fatalf("parse valid token: %v", err)
	}
	if claims.UserID != "user-1" {
		t.Errorf("user = %q", claims.UserID)
	}

	noAudience, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "user-1",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "qurafy",
			Subject:   "user-1",
			ID:        "token-no-aud",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}).SignedString([]byte(secret))
	if _, err := svc.ParseAccessToken(context.Background(), noAudience); err == nil || apperror.As(err).Code != "INVALID_ACCESS_TOKEN" {
		t.Errorf("token without audience error = %v, want INVALID_ACCESS_TOKEN", err)
	}

	wrongIssuer, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "user-1",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "someone-else",
			Subject:   "user-1",
			Audience:  jwt.ClaimStrings{jwtAudience},
			ID:        "token-wrong-iss",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Minute)),
		},
	}).SignedString([]byte(secret))
	if _, err := svc.ParseAccessToken(context.Background(), wrongIssuer); err == nil || apperror.As(err).Code != "INVALID_ACCESS_TOKEN" {
		t.Errorf("token with wrong issuer error = %v, want INVALID_ACCESS_TOKEN", err)
	}
}

func TestLogout_WithoutRefreshTokenRevokesAllForUser(t *testing.T) {
	var revokedUser string
	authRepo := &mockAuthRepo{
		revokeAllForUserFn: func(_ context.Context, userID string) error {
			revokedUser = userID
			return nil
		},
	}
	svc := New(&mockUserRepo{}, authRepo, nil, newMockRedis(), "0123456789abcdef0123456789abcdef", 15*time.Minute, 30*24*time.Hour)
	pair, _, err := svc.issueWithRefresh(context.Background(), entity.User{ID: "user-1", Email: "u@example.com"})
	if err != nil {
		t.Fatalf("issue: %v", err)
	}
	if err := svc.Logout(context.Background(), "user-1", "", pair.AccessToken); err != nil {
		t.Fatalf("logout: %v", err)
	}
	if revokedUser != "user-1" {
		t.Errorf("revoke-all user = %q, want user-1", revokedUser)
	}
}

func TestRefresh_RevokedTokenReuseRevokesFamilyAndReturns401(t *testing.T) {
	revokedAt := time.Now().Add(-time.Minute)
	var revokedFamily string
	authRepo := &mockAuthRepo{
		findForUpdateFn: func(context.Context, string) (entity.RefreshToken, error) {
			return entity.RefreshToken{
				ID: "rt-old", UserID: "user-1", FamilyID: "family-1",
				ExpiresAt: time.Now().Add(time.Hour), RevokedAt: &revokedAt,
			}, nil
		},
		revokeFamilyFn: func(_ context.Context, familyID string) error {
			revokedFamily = familyID
			return nil
		},
	}
	svc := New(&mockUserRepo{}, authRepo, nil, newMockRedis(), "0123456789abcdef0123456789abcdef", 15*time.Minute, 30*24*time.Hour)
	_, err := svc.Refresh(context.Background(), "raw")
	if err == nil || apperror.As(err).Code != "INVALID_REFRESH_TOKEN" {
		t.Fatalf("err = %v, want INVALID_REFRESH_TOKEN", err)
	}
	if revokedFamily != "family-1" {
		t.Errorf("revoked family = %q, want family-1", revokedFamily)
	}
}

func TestRefresh_RaceRotateMapsTo401AndRevokesFamily(t *testing.T) {
	var revokedFamily string
	userRepo := &mockUserRepo{
		findByIDFn: func(context.Context, string) (entity.User, error) {
			return entity.User{ID: "user-1", Email: "u@example.com"}, nil
		},
	}
	authRepo := &mockAuthRepo{
		findForUpdateFn: func(context.Context, string) (entity.RefreshToken, error) {
			return entity.RefreshToken{
				ID: "rt-active", UserID: "user-1", FamilyID: "family-2",
				ExpiresAt: time.Now().Add(time.Hour),
			}, nil
		},
		rotateFn: func(context.Context, string, entity.RefreshToken) error {
			return authrepo.ErrRefreshTokenInactive
		},
		revokeFamilyFn: func(_ context.Context, familyID string) error {
			revokedFamily = familyID
			return nil
		},
	}
	svc := New(userRepo, authRepo, nil, newMockRedis(), "0123456789abcdef0123456789abcdef", 15*time.Minute, 30*24*time.Hour)
	_, err := svc.Refresh(context.Background(), "raw")
	if err == nil || apperror.As(err).Code != "INVALID_REFRESH_TOKEN" {
		t.Fatalf("err = %v, want INVALID_REFRESH_TOKEN", err)
	}
	if revokedFamily != "family-2" {
		t.Errorf("revoked family = %q, want family-2", revokedFamily)
	}
}
