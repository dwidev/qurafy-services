package usecase

import (
	"context"
	crand "crypto/rand"
	"encoding/base64"
	"log/slog"
	"time"

	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/entitlement"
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

// SessionRollupRecorder is the seam onto the analytics rollup for group reading
// sessions. Group sessions are recorded under scope='group' so weekly/monthly
// bars can stack personal and group segments side by side. Personal streaks are
// deliberately NOT touched (BR-GROUP-12). Optional: without it, a group session
// is still saved; only the analytics segment is skipped.
type SessionRollupRecorder interface {
	RecordGroupSessionRollup(ctx context.Context, userID string, activityDate time.Time, durationSeconds, pagesRead, versesRead int, windowKey string) error
}

// AnalyticsCacheInvalidator is the seam onto the analytics read-model cache. A
// group session feeds the same rollup the personal analytics endpoint reads, so
// after writing it the caller's cached `GET /analytics` response is stale and
// must be dropped — exactly like the khatam domain does after a pause/resume.
// Optional: without it, the rollup is still written, only the cache is left to
// expire on its own TTL.
type AnalyticsCacheInvalidator interface {
	InvalidateAnalytics(ctx context.Context, userID string) error
}

// GroupNotifier is the seam onto the notification domain. The group domain never
// writes notification_items directly: it hands over the fact, and the
// notification domain decides whether to record, push, or suppress. When a
// reader's groupEnabled is false, emission is skipped entirely (no row, no push).
//
// Optional: without it, group events happen silently, which is the correct state
// for a deployment that has not enabled group notifications.
type GroupNotifier interface {
	// RecordGroupTurn records "giliran hari ini" for one member. Called by the
	// group job, once per member per day. localDate is resolved in the member's
	// own timezone by the notification domain, not here.
	RecordGroupTurn(ctx context.Context, userID, groupID, groupName string) error

	// RecordGroupTurns records "giliran hari ini" for many members of one group
	// in a single batch, so a group with several portions due the same day writes
	// one statement instead of one per member. userIDs are the distinct holders;
	// the notification domain resolves each member's switch and local date and
	// writes the rows in one statement. It returns how many rows were newly
	// created (dedup conflicts are not counted).
	RecordGroupTurns(ctx context.Context, groupID, groupName string, userIDs []string) (int, error)

	// RecordRelayOpened records the "porsi dibuka untuk relay" broadcast to every
	// member. openedCount is how many portions opened at once; a batch of N is
	// announced as ONE notification per member ("N porsi terbuka"), not N per
	// slot. Fans out to all members.
	RecordRelayOpened(ctx context.Context, groupID, groupName string, openedCount int, memberIDs []string) (int, error)

	// RecordMemberJoined records "anggota baru bergabung" to the host and the
	// other members. Used for a join-by-code and for an invitation accepted after
	// the group has already started (where the roster change really does update
	// portions).
	RecordMemberJoined(ctx context.Context, groupID, groupName, newMemberID string, notifyUserIDs []string) (int, error)

	// RecordInviteAccepted records "undangan diterima" to the HOST only. Used when
	// someone accepts an invitation while the group has NOT yet started, where the
	// member-joined body ("porsi bacaan sudah diperbarui") would be false because no
	// portions exist yet. Once the group has started, accept goes through
	// RecordMemberJoined like any other join.
	RecordInviteAccepted(ctx context.Context, groupID, groupName, newMemberID, hostUserID string) (int, error)

	// RecordGroupCompleted records "kelompok selesai" to all members. Called once
	// on the active→completed transition.
	RecordGroupCompleted(ctx context.Context, groupID, groupName string, memberIDs []string) (int, error)
}

// Service implements the Khatam Bareng use cases. All rules live here; the
// handler only parses, validates shape, and formats.
type Service struct {
	groups         repository.GroupRepository
	members        repository.MemberRepository
	relaySlots     repository.RelaySlotRepository
	sessions       repository.SessionRepository
	invites        repository.InviteRepository
	userSearch     repository.UserSearchRepository
	history        repository.HistoryRepository
	tx             repository.TxManager
	tiers          entitlement.Resolver
	personal       PersonalPlanManager
	rollup         SessionRollupRecorder
	analyticsCache AnalyticsCacheInvalidator
	notifier       GroupNotifier
	clock          func() time.Time
	newInviteCode  func() (code string, tokenHash string, err error)
	logger         *slog.Logger
}

// New builds the group service. Only the storage ports are required; the
// optional seams (personal plan, clock) are wired with the With* methods.
func New(
	groups repository.GroupRepository,
	members repository.MemberRepository,
	relaySlots repository.RelaySlotRepository,
	sessions repository.SessionRepository,
	invites repository.InviteRepository,
	userSearch repository.UserSearchRepository,
	history repository.HistoryRepository,
	tx repository.TxManager,
) *Service {
	return &Service{
		groups:        groups,
		members:       members,
		relaySlots:    relaySlots,
		sessions:      sessions,
		invites:       invites,
		userSearch:    userSearch,
		history:       history,
		tx:            tx,
		tiers:         entitlement.NewResolver(nil),
		clock:         func() time.Time { return time.Now().UTC() },
		newInviteCode: generateInviteCode,
		logger:        slog.Default(),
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

// WithSessionRollup wires the analytics rollup for group reading sessions.
// Optional: with no recorder, group sessions are still saved, only the
// scope='group' analytics segment is skipped.
func (s *Service) WithSessionRollup(recorder SessionRollupRecorder) *Service {
	s.rollup = recorder

	return s
}

// WithAnalyticsCache wires the analytics cache invalidation run after a group
// session writes the rollup, so a member's cached `GET /analytics` cannot hide
// the group contribution they just earned. Optional: with no invalidator, the
// cache is left to expire on its own TTL.
func (s *Service) WithAnalyticsCache(invalidator AnalyticsCacheInvalidator) *Service {
	s.analyticsCache = invalidator

	return s
}

// WithGroupNotifier wires the group notification seam. Optional: with no
// notifier, group events happen silently and no notification row is written.
func (s *Service) WithGroupNotifier(notifier GroupNotifier) *Service {
	if notifier != nil {
		s.notifier = notifier
	}

	return s
}

// WithLogger swaps the logger used for best-effort side effects whose failure is
// deliberately not fatal -- a portion recalculation, an activity touch. The
// default is the process logger, so one of those failures is not silent.
func (s *Service) WithLogger(logger *slog.Logger) *Service {
	if logger != nil {
		s.logger = logger
	}

	return s
}

// limitsFor resolves the binding group numbers for a host's package.
func (s *Service) limitsFor(ctx context.Context, hostUserID string) (entitlement.Limits, error) {
	return s.tiers.Limits(ctx, hostUserID)
}

// todayIn returns the current date in the host group's timezone, sebagai tengah
// malam UTC dari tanggal lokal host (konvensi DateOnly). The caller's request
// timezone is deliberately not used: a group's day is anchored to the host's
// clock (docs/features/khatam-group.md §8).
//
// PENTING: tanggal diambil langsung di loc (now.In(loc).Date()), TANPA lewat
// timeutil.DateOnly. Dulu fungsi ini melakukan now.In(loc) lalu DateOnly — dan
// DateOnly membuang zona ke Jakarta, sehingga "hari ini" host UTC/New York ikut
// tanggal Jakarta. Untuk host non-Jakarta itu menggeser batas hari (join window,
// tenggat relay, papan giliran) sampai beberapa jam.
func (s *Service) todayIn(loc *time.Location) time.Time {
	now := s.clock()
	if loc != nil {
		now = now.In(loc)
	}

	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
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

// generateInviteCode mints a short display code (6 karakter base32, tanpa
// prefix) and the matching 32-byte URL-safe token whose stored hash is returned
// (BR-GROUP-6, §10 butir 4).
//
// Kode 6 karakter memberi 32^6 ≈ 1,07 miliar ruang (30 bit) — cukup untuk
// diketik manual HANYA karena endpoint /join dilindungi rate limiter ketat.
// Tanpa batas percobaan, ruang ini bisa disapu; jangan longgarkan rate limitnya.
func generateInviteCode() (string, string, error) {
	raw := make([]byte, 32)
	if _, err := crand.Read(raw); err != nil {
		return "", "", err
	}

	token := base64.RawURLEncoding.EncodeToString(raw)

	const (
		alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // tanpa I/O/0/1 yang mudah tertukar
		codeLen  = 6
	)

	code := make([]byte, 0, codeLen)
	buf := make([]byte, 32)
	for len(code) < codeLen {
		if _, err := crand.Read(buf); err != nil {
			return "", "", err
		}
		for _, b := range buf {
			// 256 habis dibagi 32, jadi modulo ini seragam. Penjagaan tetap
			// ditulis agar bias tak muncul bila alfabet kelak diubah.
			if int(b) >= 256-(256%len(alphabet)) {
				continue
			}
			code = append(code, alphabet[int(b)%len(alphabet)])
			if len(code) == codeLen {
				break
			}
		}
	}

	return string(code), token, nil
}
