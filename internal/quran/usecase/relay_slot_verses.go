package usecase

import (
	"context"
	"fmt"
	"strings"

	"qurafy-services/pkg/apperror"
)

// VersesByRelaySlot menyajikan ayat rentang satu porsi estafet grup. Ia
// memakai inti yang sama dengan jalur personal (versesForRange) — perbedaannya
// hanya pada cara rentang diperoleh: dari porsi grup, bukan dari schedule.
//
// Otorisasi: porsi hanya terbaca bila pemanggil anggota aktif grup itu. Bila
// bukan, id dibaca sebagai tidak ditemukan (404) — konsisten dengan pola
// owner-scoped jalur personal, agar keberadaan grup tak bocor lewat status.
func (s *Service) VersesByRelaySlot(ctx context.Context, groupID, slotID, userID string, audioRecitationID int) (ScheduleVersesResponse, error) {
	if strings.TrimSpace(groupID) == "" || strings.TrimSpace(slotID) == "" {
		return ScheduleVersesResponse{}, apperror.WithMessage(apperror.ErrInvalidRequest, "group id and slot id are required")
	}

	if s.relaySlots == nil {
		return ScheduleVersesResponse{}, apperror.New("RELAY_SLOT_NOT_FOUND", "relay slot provider not configured", 500)
	}

	slot, ok, err := s.relaySlots.FindSlotForMember(ctx, groupID, slotID, userID)
	if err != nil {
		return ScheduleVersesResponse{}, fmt.Errorf("find relay slot: %w", err)
	}

	if !ok {
		return ScheduleVersesResponse{}, apperror.ErrRelaySlotNotFound
	}

	// Porsi boleh dibaca, tapi rentangnya belum terisi — tak ada ayat untuk
	// disajikan. Dibedakan dari 404 supaya klien bisa membedakan sebabnya.
	if !slot.HasRange {
		return ScheduleVersesResponse{}, apperror.ErrRelaySlotRangeUnavailable
	}

	return s.versesForRange(
		ctx,
		VerseRangeRef{GroupID: groupID, SlotID: slotID},
		rangePosition{Surah: slot.StartSurah, Verse: slot.StartAyah},
		rangePosition{Surah: slot.EndSurah, Verse: slot.EndAyah},
		audioRecitationID,
	)
}
