package usecase

import (
	"context"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/pkg/apperror"
)

// TakeSlot mengklaim porsi terbuka untuk pemanggil. Atomik: bila dua anggota
// menekan "Ambil" hampir bersamaan, tepat satu yang berhasil (§6.6).
func (s *Service) TakeSlot(ctx context.Context, groupID, slotID, userID string) (grouventity.RelaySlot, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.RelaySlot{}, err
	}

	// Porsi yang lewat hari giliran dibuka dulu, supaya porsi yang baru saja
	// lewat tenggat bisa diambil pada panggilan ini juga.
	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	// Klaim atomik di storage: satu UPDATE ... WHERE open_for_relay
	// AND assignee_id IS DISTINCT FROM pengambil (porsi lewat tenggat tetap
	// memegang assignee aslinya, tapi boleh diambil orang lain).
	taken, ok, err := s.relaySlots.Take(ctx, groupID, slotID, userID)
	if err != nil {
		return grouventity.RelaySlot{}, err
	}
	if !ok {
		// Bedakan "sudah diambil" dari "tidak terbuka": baca ulang porsi.
		existing, found, fErr := s.relaySlots.FindByID(ctx, groupID, slotID)
		if fErr != nil {
			return grouventity.RelaySlot{}, fErr
		}
		if !found {
			return grouventity.RelaySlot{}, apperror.ErrGroupNotFound
		}
		if existing.AssigneeID != nil {
			return grouventity.RelaySlot{}, apperror.ErrRelaySlotAlreadyTaken
		}
		return grouventity.RelaySlot{}, apperror.ErrRelaySlotNotOpen
	}

	_ = s.groups.TouchActivity(ctx, groupID)

	// Post-condition Take menaikkan status ke running; ambil identitas pengambil
	// (nama + foto) dari roster untuk object Member.
	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.RelaySlot{}, err
	}

	// Porsi ini baru saja diambil pemanggil → isMe:true. Belum ada sesi baca,
	// jadi tak ada yang bisa dilanjutkan (resumeFrom) maupun dirangkum
	// (sessionSummary) — keduanya null.
	holder := slotHolder{Name: nameMap(membersRows)[userID], Image: imageMap(membersRows)[userID]}
	// Pengambil pasti anggota aktif (ia baru saja lolos memberGroup); consent
	// tak relevan untuk porsinya sendiri, jadi holderIsActiveMember=true.
	return s.buildRelaySlot(taken, userID, holder, true, true, loc), nil
}
