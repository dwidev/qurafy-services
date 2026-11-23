package usecase

import (
	"context"
	"strings"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
)

// InviteInfo mengembalikan info undangan grup (host saja). Bila grup belum
// punya undangan, satu dibuat saat itu juga (§6.7).
func (s *Service) InviteInfo(ctx context.Context, groupID, userID string) (grouventity.GroupInvite, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	if err := requireActiveGroup(record); err != nil {
		return grouventity.GroupInvite{}, err
	}

	invite, err := s.ensureInvite(ctx, record)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	return s.inviteView(record, invite, s.inviteUsable(record, invite)), nil
}

// CloseInvite menutup undangan tanpa menghentikan grup (§5.2). Host saja.
func (s *Service) CloseInvite(ctx context.Context, groupID, userID string) (grouventity.GroupInvite, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	if err := requireActiveGroup(record); err != nil {
		return grouventity.GroupInvite{}, err
	}

	// Window join lewat: undangan ditutup permanen, reopen pun ditolak (§10 butir 8).
	if s.joinWindowExpired(record) {
		return grouventity.GroupInvite{}, apperror.ErrInviteWindowExpired
	}

	invite, err := s.ensureInvite(ctx, record)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	if invite.IsClosed {
		return grouventity.GroupInvite{}, apperror.ErrInviteAlreadyClosed
	}

	closed, ok, err := s.invites.Close(ctx, invite.ID)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}
	if !ok {
		return grouventity.GroupInvite{}, apperror.ErrInviteAlreadyClosed
	}

	_ = s.groups.TouchActivity(ctx, groupID)

	return s.inviteView(record, closed, s.inviteUsable(record, closed)), nil
}

// ReopenInvite membuka undangan lagi. Ditolak bila window join sudah lewat
// (§5.2, INVITE_WINDOW_EXPIRED).
func (s *Service) ReopenInvite(ctx context.Context, groupID, userID string) (grouventity.GroupInvite, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	if err := requireActiveGroup(record); err != nil {
		return grouventity.GroupInvite{}, err
	}

	if s.joinWindowExpired(record) {
		return grouventity.GroupInvite{}, apperror.ErrInviteWindowExpired
	}

	invite, err := s.ensureInvite(ctx, record)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}

	reopened, ok, err := s.invites.Reopen(ctx, invite.ID)
	if err != nil {
		return grouventity.GroupInvite{}, err
	}
	if !ok {
		return grouventity.GroupInvite{}, apperror.ErrInviteCodeNotFound
	}

	return s.inviteView(record, reopened, s.inviteUsable(record, reopened)), nil
}

// JoinInput adalah masukan join via kode/tautan.
type JoinInput struct {
	UserID             string
	Code               string
	PersonalPlanAction string // "keep" (default) | "pause"
}

// JoinResult adalah hasil join; PortionsRecalculated menandai bahwa pembagian
// porsi dihitung ulang karena komposisi berubah (§6.8).
type JoinResult struct {
	Group                grouventity.Group `json:"group"`
	PortionsRecalculated bool              `json:"portionsRecalculated"`
}

// Join menambahkan pemanggil ke grup via kode undangan. Langsung masuk tanpa
// persetujuan host; cap anggota atomik lewat row lock (§5.2, §6.8).
func (s *Service) Join(ctx context.Context, input JoinInput) (JoinResult, error) {
	if input.UserID == "" {
		return JoinResult{}, apperror.ErrUnauthorized
	}

	code := strings.TrimSpace(strings.ToUpper(input.Code))
	if code == "" {
		return JoinResult{}, apperror.ErrInviteCodeNotFound
	}

	// Pemanggil belum boleh punya keanggotaan aktif lain (satu grup aktif, §1).
	if _, found, err := s.members.FindActiveByUser(ctx, input.UserID); err != nil {
		return JoinResult{}, err
	} else if found {
		return JoinResult{}, apperror.WithMessage(apperror.ErrGroupFull, "you are already an active member of a group")
	}

	invite, found, err := s.invites.FindByCode(ctx, code)
	if err != nil {
		return JoinResult{}, err
	}
	if !found {
		return JoinResult{}, apperror.ErrInviteCodeNotFound
	}

	record, ok, err := s.groups.FindByID(ctx, invite.GroupID)
	if err != nil {
		return JoinResult{}, err
	}
	if !ok {
		return JoinResult{}, apperror.ErrInviteCodeNotFound
	}

	// Grup yang sudah tuntas/arsip tidak menerima anggota baru (§6.11). Dicek
	// sebelum IsClosed/window supaya alasannya yang paling tepat: undangannya
	// sendiri sah, yang sudah tutup adalah kelompoknya.
	if !acceptsNewMembers(record.Status) {
		return JoinResult{}, apperror.ErrInviteClosed
	}

	if invite.IsClosed {
		return JoinResult{}, apperror.ErrInviteClosed
	}

	// Window join = 7 hari pertama sejak start_date (TZ host).
	if s.joinWindowExpired(record) {
		return JoinResult{}, apperror.ErrInviteClosed
	}

	limits, err := s.limitsFor(ctx, record.HostUserID)
	if err != nil {
		return JoinResult{}, err
	}

	// Jeda rencana pribadi diputuskan di luar transaksi: kuota paket dicek
	// lewat port khatam, jadi tidak boleh menahan row lock grup.
	if input.PersonalPlanAction == "pause" {
		if err := s.pausePersonalPlan(ctx, input.UserID); err != nil {
			return JoinResult{}, err
		}
	}

	var recalculated bool
	var joinedNew bool
	err = s.tx.RunInTx(ctx, func(tx repository.GroupTx) error {
		locked, lOk, lErr := tx.LockGroup(ctx, record.ID)
		if lErr != nil {
			return lErr
		}
		if !lOk {
			return apperror.ErrInviteCodeNotFound
		}

		// Cap atomik: row lock grup membuat dua join bersamaan terserialisasi,
		// dan hitungan anggota dibaca di dalam transaksi yang sama.
		count, cErr := tx.CountActiveTx(ctx, locked.ID)
		if cErr != nil {
			return cErr
		}
		if limits.GroupMaxMembers > 0 && count >= limits.GroupMaxMembers {
			return apperror.ErrGroupFull
		}

		// Baris keanggotaan (group_id, user_id) bersifat UNIK dan tetap ada
		// meski pengguna sudah keluar. Jadi join tidak boleh buta-INSERT:
		//  - pending → angkat jadi aktif (AcceptPendingTx)
		//  - left    → reaktivasi baris yang sama (ReactivateLeftTx)
		//  - active  → sudah anggota; tidak ada yang perlu disisipkan
		//  - tidak ada baris → anggota baru (CreateMember)
		// Buta-INSERT pada kasus pending/left/active melanggar
		// UNIQUE(group_id, user_id) → 500.
		existing, found, fErr := tx.FindMembershipTx(ctx, locked.ID, input.UserID)
		if fErr != nil {
			return fErr
		}
		switch {
		case found && existing.MembershipStatus == grouventity.MembershipPending:
			if _, ok, aErr := tx.AcceptPendingTx(ctx, locked.ID, input.UserID); aErr != nil {
				return aErr
			} else if !ok {
				return apperror.ErrInviteCodeNotFound
			}
			joinedNew = true
		case found && existing.MembershipStatus == grouventity.MembershipLeft:
			if _, ok, rErr := tx.ReactivateLeftTx(ctx, locked.ID, input.UserID); rErr != nil {
				return rErr
			} else if !ok {
				return apperror.ErrInviteCodeNotFound
			}
			joinedNew = true
		case found:
			// Sudah aktif (atau status lain yang tetap berarti anggota): idempoten.
			// Jangan sisipkan baris kedua.
		default:
			if _, mErr := tx.CreateMember(ctx, locked.ID, input.UserID, grouventity.MemberRoleMember, grouventity.DefaultProgressVisible); mErr != nil {
				return mErr
			}
			joinedNew = true
		}

		// Anggota benar-benar bergabung saat grup berjalan memicu rekalkulasi
		// porsi (§10 butir 10). Join idempoten (sudah aktif) tidak memicu.
		if joinedNew && locked.IsStarted {
			recalculated = true
		}

		return nil
	})
	if err != nil {
		return JoinResult{}, err
	}

	// Rekalkulasi di luar transaksi join: porsi selesai tetap, sisanya dibagi
	// ulang memakai algoritma yang sama. Best-effort — join sudah sah.
	if recalculated {
		if rErr := s.recalculatePortions(ctx, record); rErr != nil {
			recalculated = false
		}
	}

	_ = s.groups.TouchActivity(ctx, record.ID)

	// Anggota baru (bukan idempoten re-join) memicu notifikasi. Dua jalur,
	// memilih wording yang benar (group-notifications.md §10.3), sama seperti
	// AcceptInvitation:
	//   - grup BELUM mulai → "undangan diterima" ke HOST saja, karena belum ada
	//     porsi sehingga "porsi sudah diperbarui" tidak masuk akal, dan roster
	//     sebelum hari pertama hanya perlu diketahui host.
	//   - grup SUDAH berjalan → `group_member_joined` ke host + anggota lain,
	//     karena porsi benar-benar dibagi ulang.
	// Best-effort.
	if joinedNew {
		if record.IsStarted {
			s.notifyMemberJoined(ctx, record, input.UserID)
		} else {
			s.notifyInviteAccepted(ctx, record, input.UserID)
		}
	}

	group, err := s.groupViewFor(ctx, record, input.UserID)
	if err != nil {
		return JoinResult{}, err
	}

	return JoinResult{Group: group, PortionsRecalculated: recalculated}, nil
}

// pausePersonalPlan memanggil port khatam untuk menjeda rencana pribadi. Bila
// tidak ada port (mis. belum diwiring), join tetap jalan tanpa jeda.
func (s *Service) pausePersonalPlan(ctx context.Context, userID string) error {
	if s.personal == nil {
		return nil
	}

	return s.personal.PauseActivePlan(ctx, userID)
}

// acceptsNewMembers melaporkan apakah grup masih boleh menerima anggota baru.
// Hanya grup 'active' yang menerima: grup 'completed' (khatam tuntas) dan
// 'archived' (arsip otomatis) sudah tutup. Undangan yang belum kedaluwarsa pada
// grup selesai tetap harus ditolak — kelompoknya sudah menuntaskan bacaannya,
// anggota baru tak punya porsi untuk dikerjakan.
func acceptsNewMembers(status grouventity.GroupStatus) bool {
	return status == grouventity.GroupStatusActive
}

// joinWindowExpired mengembalikan true bila window join 7 hari sudah lewat.
//
// Perbandingan dilakukan pada TANGGAL lokal host, bukan pada instan: window
// adalah "7 hari pertama sejak start_date" (docs/features/khatam-group.md §5.2),
// jadi batasnya adalah hari, bukan jam. Membandingkan instan (start_date + 7 hari
// sebagai jam) dengan today membuat batas bergeser mengikuti jam start_date —
// dan untuk host di TZ berbeda, meleset satu hari. Di sini kedua sisi dibawa ke
// tanggal lokal host lebih dulu.
func (s *Service) joinWindowExpired(record repository.GroupRecord) bool {
	loc := loadTimezone(record.HostTimezone)
	windowEndDay := s.joinWindowEndDay(record)
	today := s.todayIn(loc)

	// Bandingkan awal hari: window mencakup hari ke-7 penuh.
	return today.After(windowEndDay)
}

// joinWindowEndDay mengembalikan hari terakhir yang MASIH lolos join, sebagai
// tengah malam UTC dari tanggal lokal host (konvensi DateOnly). start_date
// diperlakukan sebagai TANGGAL, lalu dimajukan 7 hari — bukan sebagai instan
// yang jamnya ikut terbawa.
func (s *Service) joinWindowEndDay(record repository.GroupRecord) time.Time {
	loc := loadTimezone(record.HostTimezone)

	start := record.StartDate
	if start.IsZero() {
		start = s.todayIn(loc)
	}

	// Tanggal lokal host dari start, lalu +7 hari.
	y, m, d := start.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC).AddDate(0, 0, joinWindowDays)
}

// inviteUsable melaporkan apakah kode undangan saat ini benar-benar bisa
// dipakai join. Ini SATU-SATUNYA definisi kelayakan undangan: dipakai baik oleh
// penegakan Join maupun oleh field isActive yang dibaca mobile, sehingga UI tak
// bisa lagi menampilkan tombol aktif untuk undangan yang pasti ditolak.
//
// Tiga kondisi (urutan mengikuti Join agar alasannya konsisten):
//   - grup masih menerima anggota baru (bukan completed/archived),
//   - host belum menutup undangan,
//   - window join 7 hari belum lewat.
func (s *Service) inviteUsable(record repository.GroupRecord, invite repository.InviteRecord) bool {
	return acceptsNewMembers(record.Status) &&
		!invite.IsClosed &&
		!s.joinWindowExpired(record)
}

// inviteView merakit payload undangan (§6.7). usable = hasil inviteUsable:
// disajikan sebagai isActive, otoritas tunggal bagi mobile untuk tombol share.
//
// validUntil DIHITUNG LIVE dari start_date grup (inviteWindowEnd), bukan dibaca
// dari kolom group_invites.expires_at. Kolom itu hanya snapshot yang ditulis
// sekali saat undangan dibuat — dan saat itu start_date final belum tentu ada
// (StartKhatamGroupAt menggesernya saat grup benar-benar mulai). Hasilnya baris
// lama bisa memuat nilai yang menyimpang dari yang ditegakkan. Menghitung dari
// satu sumber (start_date) membuat validUntil tak bisa lagi berbohong.
func (s *Service) inviteView(record repository.GroupRecord, rec repository.InviteRecord, usable bool) grouventity.GroupInvite {
	view := grouventity.GroupInvite{
		Code:       rec.Code,
		InviteLink: inviteLinkBase + rec.Code,
		IsClosed:   rec.IsClosed,
		IsActive:   usable,
		ValidUntil: s.inviteWindowEnd(record).Format(time.RFC3339),
	}

	if rec.ClosedAt != nil {
		closedAt := rec.ClosedAt.Format(time.RFC3339)
		view.ClosedAt = &closedAt
	}

	return view
}
