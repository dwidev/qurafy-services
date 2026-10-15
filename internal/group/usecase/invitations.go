package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
)

// invitationTTL adalah masa berlaku undangan pending sebelum dianggap
// kedaluwarsa (7 hari, selaras masa tautan undangan — §10 butir 4). Berlaku
// malas (lazy): dihitung saat dibaca/di-ACC, tanpa scheduler.
const invitationTTL = 7 * 24 * time.Hour

// ListInvitations mengembalikan undangan pending pemanggil yang belum
// kedaluwarsa, untuk layar "Undangan" (§6.17).
func (s *Service) ListInvitations(ctx context.Context, userID string) ([]grouventity.GroupInvitation, error) {
	if userID == "" {
		return nil, apperror.ErrUnauthorized
	}

	// Bersihkan dulu yang sudah lewat tenggat, agar daftar & kuota konsisten.
	if err := s.members.ExpirePending(ctx, s.clock().Add(-invitationTTL)); err != nil {
		return nil, err
	}

	rows, err := s.members.ListPendingInvitations(ctx, userID, s.clock().Add(-invitationTTL))
	if err != nil {
		return nil, err
	}

	out := make([]grouventity.GroupInvitation, 0, len(rows))
	for _, row := range rows {
		out = append(out, grouventity.GroupInvitation{
			GroupID:    row.GroupID,
			GroupName:  row.GroupName,
			Mode:       row.Mode,
			TargetDate: row.TargetDate.Format("2006-01-02"),
			HostID:     row.HostID,
			HostName:   row.HostName,
			InvitedAt:  row.InvitedAt.UTC().Format(time.RFC3339),
			ExpiresAt:  row.InvitedAt.Add(invitationTTL).UTC().Format(time.RFC3339),
		})
	}

	return out, nil
}

// AcceptInvitation menerima undangan pending: pemanggil menjadi anggota aktif.
// Kapasitas dicek ULANG saat ini — pending tidak memesan slot, jadi bila grup
// sudah penuh, ACC ditolak dengan GROUP_FULL (§6.17). Bila pemanggil sudah jadi
// anggota aktif grup lain, ditolak (satu grup aktif per pengguna).
func (s *Service) AcceptInvitation(ctx context.Context, groupID, userID string) (grouventity.Group, error) {
	if userID == "" {
		return grouventity.Group{}, apperror.ErrUnauthorized
	}

	record, found, err := s.groups.FindByID(ctx, groupID)
	if err != nil {
		return grouventity.Group{}, err
	}
	if !found {
		return grouventity.Group{}, apperror.ErrGroupNotFound
	}

	// Grup yang sudah tuntas/arsip tidak menerima anggota baru (§6.11). Undangan
	// pending pada grup selesai ditolak dengan alasan yang sama seperti Join.
	if !acceptsNewMembers(record.Status) {
		return grouventity.Group{}, apperror.ErrInviteClosed
	}

	membership, ok, err := s.members.Find(ctx, groupID, userID)
	if err != nil {
		return grouventity.Group{}, err
	}
	if !ok || membership.MembershipStatus != grouventity.MembershipPending {
		// Tidak ada undangan pending (sudah diterima/ditolak/kedaluwarsa, atau
		// memang tak pernah diundang).
		return grouventity.Group{}, apperror.ErrInvitationNotFound
	}
	if expired(membership.InvitedAt, s.clock()) {
		if rejectErr := s.members.RejectPending(ctx, groupID, userID); rejectErr != nil {
			s.logger.WarnContext(ctx, "reject expired invitation failed",
				"group_id", groupID,
				"user_id", userID,
				"error", rejectErr,
			)
		}
		return grouventity.Group{}, apperror.ErrInvitationNotFound
	}

	// Window join = 7 hari pertama sejak start_date grup (§5.2). Gerbang yang
	// sama juga ada di Join lewat kode; tanpa ini undangan pending jadi jalur
	// pintas yang bisa menyusupkan anggota SETELAH komposisi terkunci — padahal
	// justru itulah yang dicegah window. Diletakkan SETELAH cek pending/TTL:
	// bila undangan itu sendiri sudah kedaluwarsa, alasan yang lebih tepat
	// adalah "undangan hilang" (INVITATION_NOT_FOUND), bukan "undangan ditutup".
	if s.joinWindowExpired(record) {
		return grouventity.Group{}, apperror.ErrInviteClosed
	}

	// Satu grup aktif per pengguna: bila sudah aktif di grup lain, tolak.
	if active, aFound, aErr := s.members.FindActiveByUser(ctx, userID); aErr != nil {
		return grouventity.Group{}, aErr
	} else if aFound && active.GroupID != groupID {
		return grouventity.Group{}, apperror.ErrAlreadyInActiveGroup
	}

	limits, err := s.limitsFor(ctx, record.HostUserID)
	if err != nil {
		return grouventity.Group{}, err
	}

	var accepted bool
	err = s.tx.RunInTx(ctx, func(tx repository.GroupTx) error {
		locked, lOk, lErr := tx.LockGroup(ctx, record.ID)
		if lErr != nil {
			return lErr
		}
		if !lOk {
			return apperror.ErrGroupNotFound
		}

		// Cap dicek di dalam transaksi, atomik terhadap row lock grup.
		count, cErr := tx.CountActiveTx(ctx, locked.ID)
		if cErr != nil {
			return cErr
		}
		if limits.GroupMaxMembers > 0 && count >= limits.GroupMaxMembers {
			return apperror.ErrGroupFull
		}

		if _, ok, aErr := tx.AcceptPendingTx(ctx, locked.ID, userID); aErr != nil {
			return aErr
		} else if !ok {
			// Balapan: undangan hilang di antara cek dan update.
			return apperror.ErrInvitationNotFound
		}
		accepted = true

		return nil
	})
	if err != nil {
		return grouventity.Group{}, err
	}
	if !accepted {
		return grouventity.Group{}, apperror.ErrInvitationNotFound
	}

	// Anggota baru saat grup berjalan memicu rekalkulasi porsi (§10 butir 10).
	// Keduanya best-effort: undangan sudah diterima, jadi kegagalan di sini tidak
	// membatalkannya, tetapi tanpa catatan seorang anggota bisa duduk tanpa porsi
	// tanpa jejak apa pun.
	if touchErr := s.groups.TouchActivity(ctx, groupID); touchErr != nil {
		s.logger.WarnContext(ctx, "touch group activity failed",
			"group_id", groupID,
			"error", touchErr,
		)
	}
	if record.IsStarted {
		if recalcErr := s.recalculatePortions(ctx, record); recalcErr != nil {
			s.logger.ErrorContext(ctx, "recalculate portions after accept failed",
				"group_id", groupID,
				"user_id", userID,
				"error", recalcErr,
			)
		}
	}

	// Anggota baru memicu notifikasi. Dua jalur, memilih wording yang benar:
	//   - grup BELUM mulai → notifikasi "undangan diterima" ke HOST saja, karena
	//     belum ada porsi sehingga "porsi sudah diperbarui" tidak masuk akal, dan
	//     roster sebelum hari pertama hanya perlu diketahui host (§10.3).
	//   - grup SUDAH berjalan → sama seperti join biasa: `group_member_joined` ke
	//     host + anggota lain, karena porsi benar-benar dibagi ulang.
	// Best-effort.
	if record.IsStarted {
		s.notifyMemberJoined(ctx, record, userID)
	} else {
		s.notifyInviteAccepted(ctx, record, userID)
	}

	updated, _, err := s.groups.FindByID(ctx, groupID)
	if err != nil {
		return grouventity.Group{}, err
	}

	return s.groupViewFor(ctx, updated, userID)
}

// RejectInvitation menolak undangan pending: baris ditandai `left` sehingga tak
// lagi muncul di daftar undangan. Bukan penghapusan data (§6.17).
func (s *Service) RejectInvitation(ctx context.Context, groupID, userID string) error {
	if userID == "" {
		return apperror.ErrUnauthorized
	}

	membership, ok, err := s.members.Find(ctx, groupID, userID)
	if err != nil {
		return err
	}
	if !ok || membership.MembershipStatus != grouventity.MembershipPending {
		return apperror.ErrInvitationNotFound
	}

	return s.members.RejectPending(ctx, groupID, userID)
}

// expired melaporkan apakah undangan (invitedAt) sudah lewat masa berlaku.
func expired(invitedAt *time.Time, now time.Time) bool {
	if invitedAt == nil {
		return false
	}

	return !invitedAt.Add(invitationTTL).After(now)
}
