package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

// MeView adalah payload GET /groups/me: grup tunggal, atau nil bila kosong.
type MeView struct {
	Group *grouventity.Group `json:"group"`
}

// Me mengembalikan grup aktif yang diikuti pemanggil, atau nil. Karena satu
// pengguna hanya mengikuti satu grup aktif, ini satu objek atau null (§6.1).
func (s *Service) Me(ctx context.Context, userID string) (MeView, error) {
	if userID == "" {
		return MeView{}, apperror.ErrUnauthorized
	}

	membership, found, err := s.members.FindActiveByUser(ctx, userID)
	if err != nil {
		return MeView{}, err
	}
	if !found {
		return MeView{Group: nil}, nil
	}

	record, ok, err := s.groups.FindByID(ctx, membership.GroupID)
	if err != nil {
		return MeView{}, err
	}
	if !ok {
		// Keanggotaan menunjuk grup yang tak ada (seharusnya mustahil karena FK).
		return MeView{Group: nil}, nil
	}

	// Lazy auto-start: bila jadwal mulai sudah tiba, grup mulai di sini juga.
	record = s.autoStartIfDue(ctx, record)

	// Lazy close: targetDate lewat → completed. Grup yang baru saja ditutup
	// bukan lagi "grup aktif" bagi pemanggil (D2).
	record = s.closeIfTargetDatePassed(ctx, record)
	if record.Status != "" && record.Status != grouventity.GroupStatusActive {
		return MeView{Group: nil}, nil
	}

	group, err := s.groupViewFor(ctx, record, userID)
	if err != nil {
		return MeView{}, err
	}

	return MeView{Group: &group}, nil
}

// ownedReturning mengembalikan record grup bila pemanggil anggota aktifnya,
// atau error sesuai aturan (§6.3): 404 bila grup tak ada, 403 bila bukan anggota.
func (s *Service) memberGroup(ctx context.Context, groupID, userID string) (repository.GroupRecord, error) {
	if userID == "" {
		return repository.GroupRecord{}, apperror.ErrUnauthorized
	}

	record, found, err := s.groups.FindByID(ctx, groupID)
	if err != nil {
		return repository.GroupRecord{}, err
	}
	if !found {
		return repository.GroupRecord{}, apperror.ErrGroupNotFound
	}

	membership, ok, err := s.members.Find(ctx, groupID, userID)
	if err != nil {
		return repository.GroupRecord{}, err
	}
	if !ok || membership.MembershipStatus != grouventity.MembershipActive {
		return repository.GroupRecord{}, apperror.ErrGroupNotMember
	}

	return record, nil
}

// hostGroup mengembalikan record grup bila pemanggil host-nya, atau error.
func (s *Service) hostGroup(ctx context.Context, groupID, userID string) (repository.GroupRecord, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return repository.GroupRecord{}, err
	}

	if record.HostUserID != userID {
		return repository.GroupRecord{}, apperror.ErrGroupHostOnly
	}

	return record, nil
}

// pendingPolicy menentukan sikap saat masih ada anggota pending (belum ACC)
// ketika grup hendak dimulai.
type pendingPolicy int

const (
	// pendingReject: tolak start dengan GROUP_MEMBERS_PENDING (start manual biasa).
	pendingReject pendingPolicy = iota
	// pendingDrop: hapus permanen anggota pending lalu mulai (force manual host).
	pendingDrop
	// pendingIgnore: mulai tanpa menyentuh pending (start otomatis tanpa manusia —
	// tidak ada yang boleh dijatuhkan tanpa persetujuan host).
	pendingIgnore
)

// StartOptions adalah pilihan saat memulai grup manual (host). Dua flag yang
// saling bebas: Force menjatuhkan anggota pending, StartNow membatalkan jadwal
// mulai di masa depan.
type StartOptions struct {
	// Force: hapus PERMANEN anggota yang belum ACC (pending), lalu mulai.
	Force bool
	// StartNow: grup berjadwal (startDate di masa depan) boleh dimulai sekarang
	// meski terkunci; start_date digeser ke hari ini. Diabaikan bila grup tidak
	// terkunci (setara start biasa).
	StartNow bool
}

// Start memindahkan grup dari ruang tunggu ke berjalan dan membagi porsi.
// Host saja. Setelah start, porsi/progres mulai dihitung (§6.5).
//
// Bila grup dijadwalkan mulai otomatis pada startDate yang masih di depan, host
// tak boleh memulai manual kecuali meminta `StartNow` — jalan keluar eksplisit
// agar salah pilih tanggal tak mengunci grup selamanya.
func (s *Service) Start(ctx context.Context, groupID, userID string, opts StartOptions) (grouventity.Group, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.Group{}, err
	}

	if err := requireActiveGroup(record); err != nil {
		return grouventity.Group{}, err
	}

	if record.IsStarted {
		return grouventity.Group{}, apperror.ErrGroupAlreadyStarted
	}

	// Terkunci: jadwal mulai masih di depan. Host menunggu tanggalnya (grup
	// mulai otomatis), kecuali meminta StartNow untuk membatalkan jadwal itu.
	if !opts.StartNow && record.StartDate.After(s.todayIn(loadTimezone(record.HostTimezone))) {
		return grouventity.Group{}, apperror.ErrGroupStartLocked
	}

	policy := pendingReject
	if opts.Force {
		policy = pendingDrop
	}

	return s.startGroup(ctx, record, userID, policy)
}

// autoStartIfDue memulai grup yang DIJADWALKAN ketika tanggalnya tiba, dipanggil
// MALAS dari jalur baca (pola lazy yang sama seperti kedaluwarsa undangan).
//
// Auto-start hanya jalan bila KETIGANYA benar (§6.5):
//  1. grup memang dijadwalkan ke depan (IsScheduled) — grup "mulai hari ini"
//     selalu menunggu host menekan Start;
//  2. tanggalnya sudah tiba;
//  3. tidak ada anggota pending — kalau ada, start ditahan agar host memutuskan
//     (tunggu ACC atau force-drop). Start tanpa manusia tak boleh mengambil
//     keputusan itu, juga tak boleh menjatuhkan siapa pun.
//
// Mengembalikan record terbaru (berjalan bila baru saja mulai, atau apa adanya
// bila belum waktunya / tak memenuhi syarat / gagal karena sebab non-fatal).
func (s *Service) autoStartIfDue(ctx context.Context, record repository.GroupRecord) repository.GroupRecord {
	if record.IsStarted {
		return record
	}

	// (1) Hanya grup berjadwal. Grup "hari ini" tak pernah auto-start.
	if !record.IsScheduled {
		return record
	}

	// (2) Belum tanggalnya.
	if record.StartDate.After(s.todayIn(loadTimezone(record.HostTimezone))) {
		return record
	}

	// (3) Ada pending → tahan. Host memutuskan lewat start manual (force).
	if pending, pErr := s.members.ListPending(ctx, record.ID); pErr == nil && len(pending) > 0 {
		return record
	}

	started, err := s.startGroup(ctx, record, record.HostUserID, pendingIgnore)
	if err != nil {
		// Gagal non-fatal (mis. grup kosong, atau balapan dengan start lain yang
		// sudah menang): panggilan baca tetap dilayani apa adanya.
		return record
	}

	return repository.GroupRecord{
		ID:              started.ID,
		HostUserID:      record.HostUserID,
		Name:            started.Name,
		Mode:            record.Mode,
		HostTimezone:    record.HostTimezone,
		StartDate:       record.StartDate,
		TargetDate:      record.TargetDate,
		IsStarted:       true,
		IsScheduled:     record.IsScheduled,
		RangeStartSurah: record.RangeStartSurah,
		RangeStartAyah:  record.RangeStartAyah,
		Status:          record.Status,
	}
}

// closeIfTargetDatePassed menutup grup secara lazy ketika targetDate sudah lewat
// (D5): grup berhenti 'active' walau masih ada porsi missed, sehingga tidak
// menggantung di slot grup aktif. Mengembalikan record terbaru; kegagalan
// penandaan tidak menggagalkan jalur baca (status hanya turunan).
func (s *Service) closeIfTargetDatePassed(ctx context.Context, record repository.GroupRecord) repository.GroupRecord {
	if record.Status != "" && record.Status != grouventity.GroupStatusActive {
		return record
	}

	today := s.todayIn(loadTimezone(record.HostTimezone))
	if !record.TargetDate.Before(today) {
		return record
	}

	completed, err := s.groups.CompleteIfTargetDatePassed(ctx, record.ID, today)
	if err != nil {
		s.logger.WarnContext(ctx, "group target-date completion failed",
			"groupID", record.ID, "error", err)
		return record
	}
	if !completed {
		return record
	}

	s.logger.InfoContext(ctx, "khatam group closed at target date", "groupID", record.ID)
	record.Status = grouventity.GroupStatusCompleted
	s.notifyGroupCompleted(ctx, record)

	return record
}

// activeMembership resolves the membership that still occupies the user's
// "one active group" slot. A group whose targetDate has passed is closed lazily
// first, so create/join tidak diblokir oleh grup yang sebenarnya sudah berakhir
// tetapi belum pernah dibaca lewat /groups/me.
func (s *Service) activeMembership(ctx context.Context, userID string) (repository.MemberRecord, bool, error) {
	membership, found, err := s.members.FindActiveByUser(ctx, userID)
	if err != nil || !found {
		return membership, found, err
	}

	record, ok, err := s.groups.FindByID(ctx, membership.GroupID)
	if err != nil {
		return repository.MemberRecord{}, false, err
	}
	if !ok {
		return repository.MemberRecord{}, false, nil
	}

	record = s.closeIfTargetDatePassed(ctx, record)
	if record.Status != "" && record.Status != grouventity.GroupStatusActive {
		return repository.MemberRecord{}, false, nil
	}

	return membership, true, nil
}

// startGroup adalah inti memulai grup yang dipakai baik oleh start manual (Start)
// maupun start otomatis (lazy saat tanggal tiba). Pemanggil menjamin `record`
// belum berjalan; sisa penjagaan (lock, porsi, penandaan) diulang di dalam
// transaksi agar aman dari balapan.
func (s *Service) startGroup(ctx context.Context, record repository.GroupRecord, userID string, policy pendingPolicy) (grouventity.Group, error) {
	if record.IsStarted {
		return grouventity.Group{}, apperror.ErrGroupAlreadyStarted
	}

	// Anggota yang diundang tapi belum menekan Terima (ACC). Mereka BUKAN anggota
	// aktif dan tidak kebagian porsi. Start manual biasa ditolak agar host sadar
	// masih ada yang menggantung, dan diberi daftarnya untuk memutuskan.
	if policy != pendingIgnore {
		pending, err := s.members.ListPending(ctx, record.ID)
		if err != nil {
			return grouventity.Group{}, err
		}
		if len(pending) > 0 && policy == pendingReject {
			return grouventity.Group{}, apperror.WithData(apperror.ErrGroupMembersPending, map[string]any{
				"pendingMembers": pendingMembersPayload(pending),
			})
		}
	}

	memberIDs, err := s.members.ListActiveUserIDs(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}
	if len(memberIDs) == 0 {
		return grouventity.Group{}, apperror.ErrGroupEmpty
	}

	loc := loadTimezone(record.HostTimezone)

	// Urutan anggota tetap: berdasarkan joined_at (paling awal dulu), agar
	// rotasi stabil dan rekalkulasi berikutnya konsisten (§10 butir 10).
	ordered, err := s.orderedMemberIDs(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}

	// Porsi dibagi dari grup "mulai hari ini". start_date bisa bergeser ke hari
	// ini bila lobby berlangsung beberapa hari.
	startDate := s.todayIn(loc)
	if startDate.After(record.TargetDate) {
		startDate = record.TargetDate
	}

	startGlobal, gErr := rangeStartGlobal(record.RangeStartSurah, record.RangeStartAyah)
	if gErr != nil {
		return grouventity.Group{}, gErr
	}

	portions := buildRelayPortions(ordered, startGlobal, startDate, record.TargetDate, loc)
	slots := make([]repository.RelaySlotRecord, 0, len(portions))
	for _, p := range portions {
		slots = append(slots, toSlotRecord(p))
	}

	var started repository.GroupRecord
	err = s.tx.RunInTx(ctx, func(tx repository.GroupTx) error {
		locked, ok, lErr := tx.LockGroup(ctx, record.ID)
		if lErr != nil {
			return lErr
		}
		if !ok {
			return apperror.ErrGroupNotFound
		}
		if locked.IsStarted {
			return apperror.ErrGroupAlreadyStarted
		}

		// Force start: buang PERMANEN anggota yang masih pending. Dilakukan di
		// dalam transaksi yang sama dengan pembuatan porsi & penandaan mulai,
		// agar tidak ada keadaan setengah jalan. Pending tak pernah jadi anggota
		// aktif sehingga tak punya porsi — tak ada yang perlu dibersihkan.
		if policy == pendingDrop {
			if _, dErr := tx.DeletePendingTx(ctx, record.ID); dErr != nil {
				return dErr
			}
		}

		// Buat porsi dan tandai grup mulai dalam satu transaksi: tidak boleh ada
		// keadaan di mana porsi sudah ada tapi is_started masih false.
		if cErr := tx.CreateRelaySlots(ctx, record.ID, slots); cErr != nil {
			return cErr
		}

		updated, ok, sErr := tx.StartGroup(ctx, record.ID, startDate)
		if sErr != nil {
			return sErr
		}
		if !ok {
			return apperror.ErrGroupAlreadyStarted
		}
		started = updated

		return nil
	})
	if err != nil {
		return grouventity.Group{}, err
	}

	_ = s.groups.TouchActivity(ctx, record.ID)

	return s.groupViewFor(ctx, started, userID)
}

// pendingMemberView adalah bentuk wire satu anggota yang belum ACC, dipakai di
// payload error GROUP_MEMBERS_PENDING saat start ditolak.
type pendingMemberView struct {
	UserID string `json:"userId"`
	Name   string `json:"name"`
	Image  string `json:"image"`
}

// pendingMembersPayload memetakan baris pending ke bentuk wire untuk Data error.
func pendingMembersPayload(rows []repository.PendingMemberRow) []pendingMemberView {
	out := make([]pendingMemberView, 0, len(rows))
	for _, r := range rows {
		out = append(out, pendingMemberView{UserID: r.UserID, Name: r.Name, Image: r.Image})
	}
	return out
}

// orderedMemberIDs mengembalikan ID anggota aktif urut joined_at menaik.
// Undangan pending dikecualikan: belum dapat porsi.
func (s *Service) orderedMemberIDs(ctx context.Context, groupID string) ([]string, error) {
	members, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return nil, err
	}
	members = activeMembers(members)

	pairs := make([]memberJoin, 0, len(members))
	for _, m := range members {
		joined := m.JoinedAt
		if joined.IsZero() {
			joined = time.Unix(0, 0)
		}
		pairs = append(pairs, memberJoin{ID: m.UserID, JoinedAt: joined})
	}

	return sortMemberIDs(pairs), nil
}

// toSlotRecord memetakan porsi algoritma ke record store.
func toSlotRecord(p relayPortion) repository.RelaySlotRecord {
	rec := repository.RelaySlotRecord{
		DayNumber:     p.DayNumber,
		ScheduledDate: timeutil.DateOnly(p.ScheduledDate),
		StartSurah:    p.StartSurah,
		StartAyah:     p.StartAyah,
		EndSurah:      p.EndSurah,
		EndAyah:       p.EndAyah,
		Status:        grouventity.RelaySlotScheduled,
		OpenForRelay:  false,
	}
	if p.AssigneeID != "" {
		id := p.AssigneeID
		rec.AssigneeID = &id
	}
	rec.SlotStart = p.SlotStart
	rec.SlotEnd = p.SlotEnd

	return rec
}
