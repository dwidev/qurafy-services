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

// Start memindahkan grup dari ruang tunggu ke berjalan dan membagi porsi.
// Host saja. Setelah start, porsi/progres mulai dihitung (§6.5).
func (s *Service) Start(ctx context.Context, groupID, userID string, force bool) (grouventity.Group, error) {
	record, err := s.hostGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.Group{}, err
	}

	if record.IsStarted {
		return grouventity.Group{}, apperror.ErrGroupAlreadyStarted
	}

	// Anggota yang diundang tapi belum menekan Terima (ACC). Mereka BUKAN anggota
	// aktif dan tidak kebagian porsi. Start normal (non-force) ditolak agar host
	// sadar masih ada yang menggantung, dan diberi daftarnya untuk memutuskan.
	pending, err := s.members.ListPending(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}
	if len(pending) > 0 && !force {
		return grouventity.Group{}, apperror.WithData(apperror.ErrGroupMembersPending, map[string]any{
			"pendingMembers": pendingMembersPayload(pending),
		})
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

	portions := buildRelayPortions(ordered, startDate, record.TargetDate, loc)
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
		if force {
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
