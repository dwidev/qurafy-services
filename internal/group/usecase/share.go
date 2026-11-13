package usecase

import (
	"context"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
)

// SlotShareSummary merakit payload share card satu porsi estafet. Tiga query
// tetap: keanggotaan+grup (memberGroup), porsi, lalu sesi porsi itu — tanpa
// perulangan per sesi atau per porsi.
//
// Aturan privasi sama dengan riwayat sesi: ringkasan menggambarkan porsi
// (unit bacaan bersama), tetapi resumePosition hanya diisi bila porsi milik
// pemanggil (BR-GROUP-1). Identitas pemegang porsi tidak dibawa.
func (s *Service) SlotShareSummary(ctx context.Context, groupID, slotID, userID string) (grouventity.RelaySlotShareSummary, error) {
	if groupID == "" || slotID == "" {
		return grouventity.RelaySlotShareSummary{}, apperror.ErrInvalidRequest
	}

	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.RelaySlotShareSummary{}, err
	}

	slot, found, err := s.relaySlots.FindByID(ctx, groupID, slotID)
	if err != nil {
		return grouventity.RelaySlotShareSummary{}, err
	}
	if !found {
		return grouventity.RelaySlotShareSummary{}, apperror.ErrRelaySlotNotFound
	}

	sessions, err := s.sessions.FindBySlot(ctx, groupID, slotID)
	if err != nil {
		return grouventity.RelaySlotShareSummary{}, err
	}

	isOwner := slot.AssigneeID != nil && *slot.AssigneeID == userID

	return grouventity.RelaySlotShareSummary{
		GroupID:        record.ID,
		GroupName:      record.Name,
		SlotID:         slot.ID,
		DayNumber:      slot.DayNumber,
		Date:           slot.ScheduledDate.Format("2006-01-02"),
		TimeRange:      formatTimeRange(slot.SlotStart, slot.SlotEnd),
		VerseRange:     verseRangeLabel(slot.StartSurah, slot.StartAyah, slot.EndSurah, slot.EndAyah),
		Start:          versePosition(slot.StartSurah, slot.StartAyah),
		End:            versePosition(slot.EndSurah, slot.EndAyah),
		VerseCount:     verseCount(slot),
		Status:         slot.Status,
		SessionSummary: sessionSummaryFor(slot.Status, isOwner, sessions),
	}, nil
}
