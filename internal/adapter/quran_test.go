package adapter

import (
	"context"
	"testing"

	grouventity "qurafy-services/internal/group/entity"
	grouprepo "qurafy-services/internal/group/repository"
)

// fakeMembers hanya melayani Find; method lain di-embed nil karena tak dipakai
// jalur ayat grup.
type fakeMembers struct {
	grouprepo.MemberRepository
	record grouprepo.MemberRecord
	found  bool
}

func (f fakeMembers) Find(context.Context, string, string) (grouprepo.MemberRecord, bool, error) {
	return f.record, f.found, nil
}

type fakeSlots struct {
	grouprepo.RelaySlotRepository
	record grouprepo.RelaySlotRecord
	found  bool
}

func (f fakeSlots) FindByID(context.Context, string, string) (grouprepo.RelaySlotRecord, bool, error) {
	return f.record, f.found, nil
}

func activeMember() fakeMembers {
	return fakeMembers{found: true, record: grouprepo.MemberRecord{MembershipStatus: grouventity.MembershipActive}}
}

func TestQuranRelaySlot_ActiveMemberWithRange(t *testing.T) {
	slots := fakeSlots{found: true, record: grouprepo.RelaySlotRecord{
		ID: "slot-3", GroupID: "grp-1",
		StartSurah: 112, StartAyah: 1, EndSurah: 114, EndAyah: 6,
	}}

	adapter := NewQuranRelaySlot(slots, activeMember())
	info, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-3", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected the slot to be found")
	}
	if !info.HasRange {
		t.Error("expected HasRange true for a fully specified range")
	}
	if info.StartSurah != 112 || info.EndAyah != 6 {
		t.Errorf("unexpected boundaries: %+v", info)
	}
}

// Grup yang belum mulai membawa boundary nol: porsi ada, tapi belum ada ayat.
func TestQuranRelaySlot_NoRangeYet(t *testing.T) {
	slots := fakeSlots{found: true, record: grouprepo.RelaySlotRecord{
		ID: "slot-3", GroupID: "grp-1",
		StartSurah: 0, StartAyah: 0, EndSurah: 0, EndAyah: 0,
	}}

	adapter := NewQuranRelaySlot(slots, activeMember())
	info, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-3", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Fatal("expected the slot to be found for a member")
	}
	if info.HasRange {
		t.Error("expected HasRange false when boundaries are zero")
	}
}

func TestQuranRelaySlot_NonMemberReadsAsNotFound(t *testing.T) {
	// Keanggotaan diperiksa lebih dulu, jadi slot tak perlu punya record: yang
	// penting adalah ok=false sehingga usecase memetakannya ke 404.
	adapter := NewQuranRelaySlot(fakeSlots{found: true}, fakeMembers{found: false})

	_, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-3", "u-outsider")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected a non-member to read as not found")
	}
}

func TestQuranRelaySlot_PendingMemberReadsAsNotFound(t *testing.T) {
	members := fakeMembers{found: true, record: grouprepo.MemberRecord{MembershipStatus: grouventity.MembershipPending}}

	adapter := NewQuranRelaySlot(fakeSlots{found: true}, members)
	_, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-3", "u-invited")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected a pending member to read as not found")
	}
}

func TestQuranRelaySlot_SlotOfAnotherGroupNotFound(t *testing.T) {
	// Repo sudah group-scoped; adapter hanya meneruskan hasilnya.
	adapter := NewQuranRelaySlot(fakeSlots{found: false}, activeMember())

	_, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-other", "user-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected a slot from another group to read as not found")
	}
}

func TestQuranRelaySlot_EmptyUserIsNotFound(t *testing.T) {
	adapter := NewQuranRelaySlot(fakeSlots{found: true}, activeMember())

	_, ok, err := adapter.FindSlotForMember(context.Background(), "grp-1", "slot-3", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected an empty user to read as not found")
	}
}
