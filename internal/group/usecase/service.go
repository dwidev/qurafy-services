package usecase

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"time"

	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
	"qurafy-services/pkg/timeutil"
)

// TierProvider is the entitlement resolver this domain consumes. Aliased to the
// shared contract so callers and tests keep the local name.
type TierProvider = entitlement.Provider

// PersonalPlanManager is the seam onto the khatam domain for the personal plan
// a member brings into a group (BR-GROUP-4, BR-GROUP-12, BR-GROUP-13). The group
// domain never touches the plan itself: when a member joins and chooses "pause",
// the group asks this port to pause their personal plan, and a quota failure is
// surfaced as PAUSE_QUOTA_EXCEEDED. It is optional.
type PersonalPlanManager interface {
	// PauseActivePlan pauses the user's active personal plan. It returns
	// apperror.ErrPauseQuotaExceeded-wrapped errors when the package's pause
	// quota is spent, and nil when there is no active plan to pause.
	PauseActivePlan(ctx context.Context, userID string) error
}

// Service implements the Khatam Bareng use cases. All rules live here; the
// handler only parses, validates shape, and formats.
type Service struct {
	groups        repository.GroupRepository
	members       repository.MemberRepository
	relaySlots    repository.RelaySlotRepository
	invites       repository.InviteRepository
	userSearch    repository.UserSearchRepository
	history       repository.HistoryRepository
	tx            repository.TxManager
	tiers         entitlement.Resolver
	personal      PersonalPlanManager
	clock         func() time.Time
	newInviteCode func() (code string, tokenHash string, err error)
}

// New builds the group service. Only the storage ports are required; the
// optional seams (personal plan, clock) are wired with the With* methods.
func New(
	groups repository.GroupRepository,
	members repository.MemberRepository,
	relaySlots repository.RelaySlotRepository,
	invites repository.InviteRepository,
	userSearch repository.UserSearchRepository,
	history repository.HistoryRepository,
	tx repository.TxManager,
) *Service {
	return &Service{
		groups:        groups,
		members:       members,
		relaySlots:    relaySlots,
		invites:       invites,
		userSearch:    userSearch,
		history:       history,
		tx:            tx,
		tiers:         entitlement.NewResolver(nil),
		clock:         func() time.Time { return time.Now().UTC() },
		newInviteCode: generateInviteCode,
	}
}

// WithTierProvider swaps the entitlement resolver. Wiring happens in cmd/api;
// tests use it to exercise the Pro limits without a subscription table.
func (s *Service) WithTierProvider(provider TierProvider) *Service {
	s.tiers = entitlement.NewResolver(provider)

	return s
}

// WithPersonalPlanManager wires the pause-on-join seam. Optional: with no
// manager, joining never pauses a personal plan.
func (s *Service) WithPersonalPlanManager(manager PersonalPlanManager) *Service {
	s.personal = manager

	return s
}

// limitsFor resolves the binding group numbers for a host's package.
func (s *Service) limitsFor(ctx context.Context, hostUserID string) (entitlement.Limits, error) {
	return s.tiers.Limits(ctx, hostUserID)
}

// today returns the current date in the host group's timezone. The caller's
// request timezone is deliberately not used: a group's day is anchored to the
// host's clock (docs/features/khatam-group.md §8).
func (s *Service) todayIn(loc *time.Location) time.Time {
	now := s.clock()
	if loc != nil {
		now = now.In(loc)
	}

	return timeutil.DateOnly(now)
}

// loadTimezone resolves an IANA name, falling back to UTC when unknown.
func loadTimezone(name string) *time.Location {
	if name == "" {
		return time.UTC
	}

	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC
	}

	return loc
}

// generateInviteCode mints a display code (GRP-XXXX-XXXX) and the matching
// 32-byte URL-safe token whose stored hash is returned (BR-GROUP-6, §10 butir 4).
func generateInviteCode() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := crand.Read(raw); err != nil {
		return "", "", err
	}

	token := base64.RawURLEncoding.EncodeToString(raw)

	codeBytes := make([]byte, 8)
	if _, err := crand.Read(codeBytes); err != nil {
		return "", "", err
	}

	const alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // tanpa I/O/0/1 yang mudah tertukar
	code := make([]byte, 8)
	for i := range code {
		code[i] = alphabet[int(codeBytes[i])%len(alphabet)]
	}

	display := "GRP-" + string(code[0:4]) + "-" + string(code[4:8])

	return display, token, nil
}
