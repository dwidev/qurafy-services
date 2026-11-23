package usecase

import (
	"context"
	"testing"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
)

func TestSlotShareSummary_ReturnsGroupAndSlotContext(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	store.sessions[groupID] = []repository.SessionRecord{{
		ID:              "sess-share-1",
		GroupID:         groupID,
		SlotID:          slotID,
		Start:           versePtr(2, 1),
		End:             versePtr(2, 20),
		DurationSeconds: 900,
	}}

	got, err := svc.SlotShareSummary(context.Background(), groupID, slotID, "u-host")
	if err != nil {
		t.Fatalf("SlotShareSummary: %v", err)
	}

	if got.GroupID != groupID || got.GroupName != "Joinable" {
		t.Errorf("konteks grup salah: %+v", got)
	}
	if got.SlotID != slotID || got.DayNumber != 1 || got.VerseRange == "" {
		t.Errorf("konteks porsi salah: %+v", got)
	}
	if got.SessionSummary == nil || got.SessionSummary.SessionCount != 1 {
		t.Fatalf("ringkasan sesi salah: %+v", got.SessionSummary)
	}
	if got.SessionSummary.ResumePosition == nil || got.SessionSummary.ResumePosition.Verse != 21 {
		t.Errorf("resumePosition pemilik porsi salah: %+v", got.SessionSummary.ResumePosition)
	}
}

func TestSlotShareSummary_HidesAnotherHoldersResumePosition(t *testing.T) {
	svc, store, groupID, slotID := seedStartedGroup(t, "u-host")
	store.members[groupID] = append(store.members[groupID], repository.MemberRow{
		UserID: "u-member", Role: grouventity.MemberRoleMember,
		MembershipStatus: grouventity.MembershipActive, JoinedAt: time.Now(), Name: "u-member",
	})
	store.sessions[groupID] = []repository.SessionRecord{{
		ID:              "sess-share-2",
		GroupID:         groupID,
		SlotID:          slotID,
		Start:           versePtr(2, 1),
		End:             versePtr(2, 10),
		DurationSeconds: 300,
	}}

	got, err := svc.SlotShareSummary(context.Background(), groupID, slotID, "u-member")
	if err != nil {
		t.Fatalf("SlotShareSummary: %v", err)
	}

	if got.SessionSummary == nil {
		t.Fatal("sessionSummary nil, mau terisi")
	}
	if got.SessionSummary.ResumePosition != nil {
		t.Errorf("resumePosition anggota lain bocor: %+v", got.SessionSummary.ResumePosition)
	}
}

func TestSlotShareSummary_RejectsNonMemberAndMissingSlot(t *testing.T) {
	svc, _, groupID, slotID := seedStartedGroup(t, "u-host")
	ctx := context.Background()

	if _, err := svc.SlotShareSummary(ctx, groupID, slotID, "u-stranger"); !hasCode(err, apperror.ErrGroupNotMember) {
		t.Errorf("non-member: err = %v, mau GROUP_NOT_MEMBER", err)
	}

	if _, err := svc.SlotShareSummary(ctx, groupID, "slot-hantu", "u-host"); !hasCode(err, apperror.ErrRelaySlotNotFound) {
		t.Errorf("slot hantu: err = %v, mau RELAY_SLOT_NOT_FOUND", err)
	}
}

func versePtr(surah, ayah int) *grouventity.VersePosition {
	pos := grouventity.VersePosition{Surah: surah, Verse: ayah}
	return &pos
}
