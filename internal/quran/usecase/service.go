package usecase

import (
	"context"
	"encoding/json"
	"time"

	"qurafy-services/internal/quran/repository"
	redispkg "qurafy-services/pkg/redis"
)

type ScheduleInfo struct {
	ID         string
	StartPage  int
	EndPage    int
	StartSurah int
	StartVerse int
	EndSurah   int
	EndVerse   int
}

// ScheduleReader resolves a khatam schedule to the narrow boundary data the
// Quran domain needs. The only lookup exposed to client-facing requests is the
// owner-scoped variant; there is no non-owner lookup in this port.
type ScheduleReader interface {
	FindScheduleForUser(ctx context.Context, scheduleID, userID string) (ScheduleInfo, bool, error)
}

// RelaySlotInfo adalah boundary satu porsi estafet grup yang dibutuhkan domain
// Quran: rentang ayatnya, plus penanda apakah rentang itu sudah terisi.
//
// HasRange false berarti porsi belum punya rentang ayat (mis. grup belum mulai),
// sehingga tak ada ayat yang bisa disajikan.
type RelaySlotInfo struct {
	ID         string
	GroupID    string
	StartSurah int
	StartAyah  int
	EndSurah   int
	EndAyah    int
	HasRange   bool
}

// RelaySlotReader resolves a group relay slot to the boundary data the Quran
// domain needs. Seperti ScheduleReader, hanya varian yang sudah menyaring
// keanggotaan pemanggil yang diekspos — tidak ada lookup lintas grup di port ini.
type RelaySlotReader interface {
	FindSlotForMember(ctx context.Context, groupID, slotID, userID string) (RelaySlotInfo, bool, error)
}

type Service struct {
	repo          repository.QuranRepository
	cache         redispkg.Store
	schedules     ScheduleReader
	relaySlots    RelaySlotReader
	tafsirFetcher TafsirFetcher
}

const (
	defaultCacheTTL = 24 * time.Hour
	rangeCacheTTL   = 6 * time.Hour
)

func New(repo repository.QuranRepository, cache redispkg.Store, schedules ScheduleReader) *Service {
	return &Service{repo: repo, cache: cache, schedules: schedules}
}

// WithRelaySlotReader melengkapi Service dengan pembaca porsi estafet grup,
// supaya jalur grup bisa menyajikan ayat dari rentang porsinya. Dipisah dari New
// agar pemanggil yang hanya butuh jalur personal (termasuk test) tak berubah.
func (s *Service) WithRelaySlotReader(relaySlots RelaySlotReader) *Service {
	s.relaySlots = relaySlots
	return s
}

func (s *Service) cached(ctx context.Context, key string, load func() (json.RawMessage, error)) (json.RawMessage, error) {
	return s.cachedWithTTL(ctx, key, defaultCacheTTL, load)
}

func (s *Service) cachedWithTTL(ctx context.Context, key string, ttl time.Duration, load func() (json.RawMessage, error)) (json.RawMessage, error) {
	if s.cache != nil {
		if value, found, err := s.cache.Get(ctx, key); err == nil && found {
			return json.RawMessage(value), nil
		}
	}

	payload, err := load()
	if err != nil {
		return nil, err
	}

	if s.cache != nil {
		_ = s.cache.Set(ctx, key, string(payload), ttl)
	}

	return payload, nil
}
