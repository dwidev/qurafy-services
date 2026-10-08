package usecase

import (
	"context"
	"sort"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

// Detail mengembalikan seluruh data layar Detail dalam satu payload (§6.3):
// group + members + potongan relaySlots + openRelayCount. Daftar bagian terbuka
// TIDAK diikutkan di sini — klien memuatnya dari endpoint relay-slots
// berpaginasi (?status=open); hanya jumlahnya yang dikirim sebagai badge.
func (s *Service) Detail(ctx context.Context, groupID, userID string) (grouventity.GroupDetail, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	// Lazy auto-start: bila jadwal mulai sudah tiba, grup mulai di sini juga
	// (sebelum tenggat relay & roster dihitung, agar payload cermin berjalan).
	record = s.autoStartIfDue(ctx, record)

	loc := loadTimezone(record.HostTimezone)

	// Menerapkan tenggat relay: porsi yang lewat hari giliran langsung terbuka
	// (§10 butir 3), supaya payload cermin keadaan sebenarnya.
	s.settleRelayDeadlines(ctx, record, loc)

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	consent := consentMap(membersRows)
	names := nameMap(membersRows)

	v := viewer{ID: userID, IsHost: record.HostUserID == userID}
	// Host melihat semua pemegang porsi; consent map diangkat agar buildRelaySlot
	// tidak menandai isHidden untuk porsi milik anggota tanpa consent.
	holderConsent := effectiveConsent(consent, v.IsHost)

	// Roster diambil sekali; dipakai untuk group.members sekaligus agar tak ada
	// query kedua (groupViewFor akan mengulang ListActive).
	group, err := s.groupViewWithMembers(ctx, record, userID, membersRows)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	detail := grouventity.GroupDetail{
		Group:          group,
		RelaySlots:     []grouventity.RelaySlot{},
		OpenRelayCount: 0,
	}

	// Ruang tunggu: belum ada porsi (§6.3 aturan payload).
	if !record.IsStarted {
		return detail, nil
	}

	all, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	slots, hero := s.upcomingSlots(ctx, groupID, all, userID, loc, names, holderConsent)
	detail.RelaySlots = slots
	detail.MySlot = hero
	detail.OpenRelayCount = len(openSlots(all))

	return detail, nil
}

// RelaySlots adalah papan giliran penuh, berpaginasi (§6.4).
func (s *Service) RelaySlots(ctx context.Context, groupID, userID string, params pagination.Params, status string, onDate *time.Time) ([]grouventity.RelaySlot, pagination.Meta, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	// Filter status: "open" dipetakan ke porsi terbuka; sisanya diteruskan apa
	// adanya ke query kolom status.
	var statusFilter *string
	openOnly := false
	switch status {
	case "", "all":
	case "open":
		// Porsi terbuka adalah flag turunan, bukan kolom status. Filter ini
		// dikerjakan DI QUERY (openOnly), bukan setelah fetch, supaya satu
		// halaman benar-benar berisi porsi terbuka dan `total` akurat.
		openOnly = true
	case "scheduled", "running", "done", "missed":
		value := status
		statusFilter = &value
	default:
		return nil, pagination.Meta{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be one of: all, scheduled, running, done, missed, open")
	}

	// Limit & offset datang dari handler (bawaan 20/halaman, §3.20.4).
	limit := params.Limit
	records, total, err := s.relaySlots.ListPaged(ctx, groupID, statusFilter, onDate, openOnly, limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, err
	}

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return nil, pagination.Meta{}, err
	}
	names := nameMap(membersRows)
	consent := consentMap(membersRows)

	// Host melihat semua pemegang porsi: naikkan consent map agar nama pemegang
	// muncul (isHidden:false) untuk seluruh porsi.
	holderConsent := effectiveConsent(consent, record.HostUserID == userID)

	slots := make([]grouventity.RelaySlot, 0, len(records))
	resume := s.newResumeReader(ctx, groupID, userID)
	for _, rec := range records {
		slots = append(slots, s.buildSlotWithHolder(rec, userID, names, holderConsent, resume.forSlot(rec)))
	}

	return slots, pagination.NewMeta(params, total), nil
}

// settleRelayDeadlines menandai porsi lewat hari giliran sebagai missed lalu
// membukanya untuk relay (BR-GROUP-9 tenggat, §10 butir 3). Best-effort: error
// hanya memengaruhi tampilan, bukan kebenaran data.
func (s *Service) settleRelayDeadlines(ctx context.Context, record repository.GroupRecord, loc *time.Location) {
	if !record.IsStarted {
		return
	}

	yesterday := s.todayIn(loc)
	_ = s.relaySlots.MarkPastMissed(ctx, record.ID, yesterday)
	_ = s.relaySlots.OpenMissed(ctx, record.ID, yesterday)
}

// upcomingSlots mengambil potongan giliran Detail (§10 butir 16):
//
//   - Satu giliran pemanggil pada/setelah hari ini sebagai hero ("giliranku").
//   - Lalu giliran-giliran berikutnya MILIK SIAPA PUN, urut waktu global —
//     supaya layar menampilkan papan giliran GRUP, bukan hanya porsi pemanggil.
//
// Porsi pemanggil yang lain TIDAK ikut memenuhi kuota: kalau ikut, pemanggil
// dengan giliran padat akan menghabiskan seluruh kuota dan giliran anggota lain
// tak pernah tampil. Bila pemanggil tak punya giliran mendatang, potongan tetap
// diisi giliran grup (hero absen).
//
// Mengembalikan potongan ([]RelaySlot) sekaligus hero (giliran pemanggil
// terdekat) sebagai objek terpisah untuk kartu utama — nil bila pemanggil tak
// punya giliran mendatang. Hero DIHITUNG SEKALI di sini agar GroupDetail.MySlot
// dan relaySlots konsisten (satu sumber).
func (s *Service) upcomingSlots(ctx context.Context, groupID string, all []repository.RelaySlotRecord, userID string, loc *time.Location, names map[string]string, consent map[string]bool) ([]grouventity.RelaySlot, *grouventity.RelaySlot) {
	today := s.todayIn(loc)
	resume := s.newResumeReader(ctx, groupID, userID)

	mine := make([]repository.RelaySlotRecord, 0)
	rest := make([]repository.RelaySlotRecord, 0)

	for _, rec := range all {
		if rec.AssigneeID != nil && *rec.AssigneeID == userID {
			mine = append(mine, rec)
		} else {
			rest = append(rest, rec)
		}
	}

	sortByTime(mine)
	sortByTime(rest)

	out := make([]grouventity.RelaySlot, 0, detailSlotCount+1)

	// (1) Hero: giliran pemanggil paling awal pada/setelah hari ini.
	var hero *grouventity.RelaySlot
	var heroRecID string
	for i := range mine {
		if !mine[i].ScheduledDate.Before(today) {
			slot := s.buildSlotWithHolder(mine[i], userID, names, consent, resume.forSlot(mine[i]))
			hero = &slot
			heroRecID = mine[i].ID
			out = append(out, slot)
			break
		}
	}

	// (2) Isi sisa kuota dari giliran berikutnya siapa pun, urut waktu global.
	// Porsi pemanggil yang lain dilewati (kecuali yang sudah jadi hero) agar
	// giliran anggota lain kebagian tempat.
	for _, rec := range rest {
		if len(out) >= detailSlotCount+1 {
			break
		}
		if rec.ScheduledDate.Before(today) {
			continue
		}
		out = append(out, s.buildSlotWithHolder(rec, userID, names, consent, resume.forSlot(rec)))
	}

	// (3) Bila giliran grup masih kurang (mis. grup kecil & mayoritas porsi milik
	// pemanggil), lengkapi dari porsi pemanggil lain yang belum dipakai.
	if len(out) < detailSlotCount+1 {
		for _, rec := range mine {
			if len(out) >= detailSlotCount+1 {
				break
			}
			if rec.ID == heroRecID {
				continue
			}
			if rec.ScheduledDate.Before(today) {
				continue
			}
			out = append(out, s.buildSlotWithHolder(rec, userID, names, consent, resume.forSlot(rec)))
		}
	}

	// Urutkan ulang berdasarkan waktu agar papan terbaca kronologis: hero tidak
	// selalu paling awal bila ada giliran grup yang lebih dekat. Pemanggil tetap
	// dapat melihat gilirannya sendiri lewat isMe.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].DayNumber < out[j].DayNumber
	})

	return out, hero
}

// buildSlotWithHolder merakit porsi dengan nama & consent pemegangnya.
//
// resume adalah posisi lanjut porsi ini (bila pemanggil pemegangnya); ia di-set
// di sini karena buildRelaySlot tak melakukan I/O dan karenanya tak bisa
// mencarinya sendiri. Lihat resumeReader.
func (s *Service) buildSlotWithHolder(rec repository.RelaySlotRecord, viewerUserID string, names map[string]string, consent map[string]bool, resume *grouventity.VersePosition) grouventity.RelaySlot {
	var holderName string
	var holderConsent bool
	if rec.AssigneeID != nil {
		holderName = names[*rec.AssigneeID]
		holderConsent = consent[*rec.AssigneeID]
	}

	slot := buildRelaySlot(rec, viewerUserID, holderName, holderConsent)
	slot.ResumeFrom = resume
	return slot
}

// resumeReader menghitung posisi lanjut porsi pemanggil, dengan cache per
// permintaan supaya porsi yang sama tak di-query dua kali (mis. entri hero yang
// muncul lagi sebagai pengisi kuota di upcomingSlots).
//
// Porsi milik anggota lain tak pernah di-query dan selalu nil: layar baca hanya
// butuh miliknya sendiri, dan ini sekaligus mencegah progres anggota tanpa
// consent bocor lewat isHidden.
//
// Best-effort: kegagalan membaca sesi hanya menghilangkan petunjuk lanjutan,
// bukan menggagalkan tampilan papan (sejalan dengan settleRelayDeadlines).
type resumeReader struct {
	svc      *Service
	ctx      context.Context
	groupID  string
	userID   string
	cache    map[string]*grouventity.VersePosition
	loadedAt map[string]bool
}

func (s *Service) newResumeReader(ctx context.Context, groupID, userID string) *resumeReader {
	return &resumeReader{
		svc:      s,
		ctx:      ctx,
		groupID:  groupID,
		userID:   userID,
		cache:    make(map[string]*grouventity.VersePosition),
		loadedAt: make(map[string]bool),
	}
}

func (r *resumeReader) forSlot(rec repository.RelaySlotRecord) *grouventity.VersePosition {
	if rec.AssigneeID == nil || *rec.AssigneeID != r.userID {
		return nil
	}
	if r.loadedAt[rec.ID] {
		return r.cache[rec.ID]
	}
	r.loadedAt[rec.ID] = true

	sessions, err := r.svc.sessions.FindBySlot(r.ctx, r.groupID, rec.ID)
	if err != nil {
		// Biarkan cache bernilai nil: petunjuk lanjutan hilang, papan tetap tampil.
		return nil
	}

	r.cache[rec.ID] = resumeFromFor(rec.Status, sessions)
	return r.cache[rec.ID]
}

// openSlots menyaring porsi yang terbuka untuk relay.
func openSlots(all []repository.RelaySlotRecord) []repository.RelaySlotRecord {
	out := make([]repository.RelaySlotRecord, 0)
	for _, rec := range all {
		if rec.OpenForRelay && rec.AssigneeID == nil {
			out = append(out, rec)
		}
	}
	return out
}

// sortByTime mengurutkan porsi menurut hari lalu jam (papan selalu urut waktu).
func sortByTime(records []repository.RelaySlotRecord) {
	sort.SliceStable(records, func(i, j int) bool {
		if !sameDay(records[i].ScheduledDate, records[j].ScheduledDate) {
			return records[i].ScheduledDate.Before(records[j].ScheduledDate)
		}
		return minuteOfDay(records[i].SlotStart) < minuteOfDay(records[j].SlotStart)
	})
}

// nameMap & consentMap meringkas roster untuk lookup nama/consent.
func nameMap(rows []repository.MemberRow) map[string]string {
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.Name
	}
	return out
}

func consentMap(rows []repository.MemberRow) map[string]bool {
	out := make(map[string]bool, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.ProgressVisible
	}
	return out
}

// effectiveConsent mengembalikan consent map yang dipakai buildRelaySlot. Saat
// pemanggil adalah host, seluruh anggota dianggap consent supaya nama pemegang
// porsi tampil (host melihat semua, tidak ada yang disembunyikan). Untuk
// anggota biasa, map dikembalikan apa adanya (BR-GROUP-1 tetap berlaku).
func effectiveConsent(consent map[string]bool, viewerIsHost bool) map[string]bool {
	if !viewerIsHost {
		return consent
	}

	out := make(map[string]bool, len(consent))
	for id := range consent {
		out[id] = true
	}

	return out
}

func sameDay(a, b time.Time) bool {
	return timeutil.DateOnly(a).Equal(timeutil.DateOnly(b))
}

func minuteOfDay(t *time.Time) int {
	if t == nil {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}
