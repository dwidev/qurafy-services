package adapter

import (
	"context"

	grouventity "qurafy-services/internal/group/entity"
	grouprepo "qurafy-services/internal/group/repository"
	khatamentity "qurafy-services/internal/khatam/entity"
	khatamrepo "qurafy-services/internal/khatam/repository"
	quranusecase "qurafy-services/internal/quran/usecase"
)

// QuranSchedule exposes khatam schedule boundaries to the quran domain as the
// narrower information quran needs for navigation.
type QuranSchedule struct {
	schedules khatamrepo.ScheduleRepository
}

// NewQuranSchedule builds a QuranSchedule adapter.
func NewQuranSchedule(schedules khatamrepo.ScheduleRepository) *QuranSchedule {
	return &QuranSchedule{schedules: schedules}
}

func (a *QuranSchedule) FindScheduleForUser(ctx context.Context, scheduleID, userID string) (quranusecase.ScheduleInfo, bool, error) {
	schedule, ok, err := a.schedules.FindByIDForUser(ctx, scheduleID, userID)
	if err != nil || !ok {
		return quranusecase.ScheduleInfo{}, ok, err
	}

	return toScheduleInfo(schedule), true, nil
}

func toScheduleInfo(schedule khatamentity.PlanSchedule) quranusecase.ScheduleInfo {
	return quranusecase.ScheduleInfo{
		ID:         schedule.ID,
		StartPage:  schedule.StartPosition.Page,
		EndPage:    schedule.EndPosition.Page,
		StartSurah: schedule.StartPosition.Surah,
		StartVerse: schedule.StartPosition.Verse,
		EndSurah:   schedule.EndPosition.Surah,
		EndVerse:   schedule.EndPosition.Verse,
	}
}

// QuranRelaySlot exposes group relay-slot boundaries to the quran domain, so the
// reader can serve the verses of a group portion through the same path as a
// personal schedule.
type QuranRelaySlot struct {
	slots   grouprepo.RelaySlotRepository
	members grouprepo.MemberRepository
}

// NewQuranRelaySlot builds a QuranRelaySlot adapter.
func NewQuranRelaySlot(slots grouprepo.RelaySlotRepository, members grouprepo.MemberRepository) *QuranRelaySlot {
	return &QuranRelaySlot{slots: slots, members: members}
}

// FindSlotForMember resolves a portion only for a caller who is an active member
// of that group. A non-member — or a portion of another group — reads as not
// found, so the group's existence never leaks through the status code.
func (a *QuranRelaySlot) FindSlotForMember(ctx context.Context, groupID, slotID, userID string) (quranusecase.RelaySlotInfo, bool, error) {
	if userID == "" {
		return quranusecase.RelaySlotInfo{}, false, nil
	}

	membership, ok, err := a.members.Find(ctx, groupID, userID)
	if err != nil {
		return quranusecase.RelaySlotInfo{}, false, err
	}
	if !ok || membership.MembershipStatus != grouventity.MembershipActive {
		return quranusecase.RelaySlotInfo{}, false, nil
	}

	// FindByID sudah ter-scope grup, jadi porsi milik grup lain pun tak ketemu.
	slot, ok, err := a.slots.FindByID(ctx, groupID, slotID)
	if err != nil || !ok {
		return quranusecase.RelaySlotInfo{}, ok, err
	}

	return toRelaySlotInfo(slot), true, nil
}

func toRelaySlotInfo(slot grouprepo.RelaySlotRecord) quranusecase.RelaySlotInfo {
	return quranusecase.RelaySlotInfo{
		ID:         slot.ID,
		GroupID:    slot.GroupID,
		StartSurah: slot.StartSurah,
		StartAyah:  slot.StartAyah,
		EndSurah:   slot.EndSurah,
		EndAyah:    slot.EndAyah,
		// Rentang dianggap terisi hanya bila keempat boundary valid — sama dengan
		// syarat versePosition mengembalikan non-nil di domain grup.
		HasRange: slot.StartSurah >= 1 && slot.StartAyah >= 1 &&
			slot.EndSurah >= 1 && slot.EndAyah >= 1,
	}
}
