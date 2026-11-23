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

// RelaySlotsOptions menampung filter papan giliran berpaginasi. Field kosong
// mereproduksi perilaku lama: seluruh papan, urut terlama → terbaru.
type RelaySlotsOptions struct {
	// Status: "" / "all" = semua; "open" = porsi terbuka; atau salah satu
	// status kolom ("scheduled"|"taken"|"done"|"missed").
	Status string
	// OnDate menyaring porsi tepat pada satu tanggal giliran; nil = semua.
	OnDate *time.Time
	// Today menyaring porsi tepat pada HARI INI menurut zona host grup.
	// Di-resolve di service (server tahu TZ host; klien tidak). Bila true,
	// ia menggantikan OnDate.
	Today bool
	// Mine membatasi ke giliran yang masih dipegang pemanggil.
	Mine bool
	// NewestFirst membalik urutan (terbaru → terlama); false = terlama → terbaru.
	NewestFirst bool
}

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
	// (§10 butir 3), supaya payload cermin keadaan sebenarnya. Dilakukan SEBELUM
	// penutupan targetDate agar status porsi terakhir sudah final.
	s.settleRelayDeadlines(ctx, record, loc)

	// Lazy close: targetDate lewat → completed, walau masih ada porsi missed (D5).
	record = s.closeIfTargetDatePassed(ctx, record)

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	names := nameMap(membersRows)
	images := imageMap(membersRows)

	// Roster diambil sekali; progres per-anggota dihitung di sini lewat agregat
	// (satu baris per anggota), jadi tak perlu menarik seluruh papan.
	progress, err := s.rosterProgress(ctx, record)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	group, err := s.groupViewWithMembers(ctx, record, userID, membersRows, progress)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}

	detail := grouventity.GroupDetail{
		Group:          group,
		RelaySlots:     []grouventity.RelaySlot{},
		OpenRelayCount: 0,
		MySlots:        []grouventity.RelaySlot{},
	}

	// Ruang tunggu: belum ada porsi (§6.3 aturan payload).
	if !record.IsStarted {
		return detail, nil
	}

	// Papan giliran & MySlots diambil lewat query BER-LIMIT, bukan dengan
	// menarik seluruh porsi grup. Potongan yang dikirim memang sedikit
	// (detailSlotCount+1 di relaySlots; MySlots hanya milik pemanggil), jadi
	// membatasi di query menghindari mematerialisasi papan panjang.
	slots, mySlots := s.upcomingSlots(ctx, groupID, userID, loc, names, images)
	detail.RelaySlots = slots
	detail.MySlots = mySlots

	// Badge "Bagian terbuka" dihitung di database. Angkanya = porsi terbuka yang
	// BISA DIBANTU pemanggil (bukan total grup): porsi lampau yang masih dipegang
	// pemanggil tak dihitung — sudah ada di mySlots. Dengan begitu badge selalu
	// sama dengan daftar §6.4 ?status=open. (Analitik tetap pakai CountOpen.)
	today := s.todayIn(loc)

	openCount, err := s.relaySlots.CountOpenForViewer(ctx, groupID, userID, today)
	if err != nil {
		return grouventity.GroupDetail{}, err
	}
	detail.OpenRelayCount = openCount

	// Tombol "Susun ulang" (§6.6b) hanya relevan bagi HOST saat ada porsi terbuka
	// di hari-hari mendatang — tanpa itu RegenerateRelay no-op. Sengaja TIDAK
	// menarik papan penuh: satu EXISTS lewat agregat, dan hanya untuk host, agar
	// biaya Detail tetap datar. Anggota biasa selalu false (mereka tak boleh
	// regenerate), jadi klien bisa langsung memakai flag ini untuk show/hide.
	if record.HostUserID == userID && (record.Status == "" || record.Status == grouventity.GroupStatusActive) {
		hasOpenFuture, err := s.relaySlots.ExistsOpenAfter(ctx, groupID, today)
		if err != nil {
			return grouventity.GroupDetail{}, err
		}
		detail.CanRegenerateRelay = hasOpenFuture
	}

	return detail, nil
}

// RelaySlots adalah papan giliran penuh, berpaginasi (§6.4).
//
// Filter (semua opsional, lihat handler untuk parsing):
//   - status: all|scheduled|taken|done|missed|open
//   - onDate: satu tanggal giliran
//   - mine: hanya giliran milik pemanggil
//   - sort: oldest (bawaan) | newest
//
// Summary yang dikembalikan adalah agregat SELURUH grup (total/done/open porsi),
// bukan turunan halaman ini — jadi nilainya sama untuk kombinasi filter apa pun.
func (s *Service) RelaySlots(ctx context.Context, groupID, userID string, params pagination.Params, opts RelaySlotsOptions) ([]grouventity.RelaySlot, pagination.Meta, grouventity.RelaySlotsSummary, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, err
	}

	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	// Filter status: "open" dipetakan ke porsi terbuka; sisanya diteruskan apa
	// adanya ke query kolom status.
	var statusFilter *string
	openOnly := false
	switch opts.Status {
	case "", "all":
	case "open":
		// Porsi terbuka adalah flag turunan, bukan kolom status. Filter ini
		// dikerjakan DI QUERY (openOnly), bukan setelah fetch, supaya satu
		// halaman benar-benar berisi porsi terbuka dan `total` akurat.
		openOnly = true
	case "scheduled", "taken", "done", "missed":
		value := opts.Status
		statusFilter = &value
	default:
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be one of: all, scheduled, taken, done, missed, open")
	}

	filter := repository.RelaySlotListFilter{
		Status:      statusFilter,
		OnDate:      opts.OnDate,
		OpenOnly:    openOnly,
		NewestFirst: opts.NewestFirst,
	}
	// `date=today` di-resolve di sini memakai zona host: klien tak perlu (dan
	// tak selalu bisa) menghitung tanggal hari ini dalam TZ grup.
	if opts.Today {
		today := s.todayIn(loc)
		filter.OnDate = &today
	}
	if opts.Mine {
		filter.MineUserID = userID
	}

	// Papan "terbuka" = daftar bagian yang bisa DIBANTU orang lain. Porsi lampau
	// yang masih dipegang pemanggil sendiri tak perlu tampil di sini (ia sudah ada
	// di "Giliranku"): menyembunyikannya mencegah "membantu diri sendiri". Porsi
	// lampau tanpa pemegang / milik anggota lain TETAP tampil — merekalah yang
	// bisa membantunya. Karena ini bergantung pemanggil, pengecualian dikerjakan
	// DI QUERY (lihat filter) agar totalItems ikut akurat. Hanya untuk `open`.
	if openOnly {
		today := s.todayIn(loc)
		filter.ViewerID = userID
		filter.ExcludePastMineBefore = &today
	}

	// Limit & offset datang dari handler (bawaan 20/halaman, §3.20.4).
	limit := params.Limit
	records, total, err := s.relaySlots.ListPaged(ctx, groupID, filter, limit, params.Offset())
	if err != nil {
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, err
	}

	// Ringkasan seluruh grup (agregat DB), dipakai header "X bagian · Y selesai".
	// totalSlots/doneSlots = angka GRUP. openSlots = angka "bisa kubantu" (viewer-
	// aware): porsi lampau milik pemanggil tak dihitung, sama seperti openRelayCount
	// & daftar ?status=open. Selalu dihitung (bukan hanya saat status=open) agar
	// arti field konsisten di semua kombinasi filter.
	summary, err := s.relaySlots.CountSummary(ctx, groupID)
	if err != nil {
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, err
	}

	openForViewer, err := s.relaySlots.CountOpenForViewer(ctx, groupID, userID, s.todayIn(loc))
	if err != nil {
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, err
	}
	summary.OpenSlots = openForViewer

	// Nama & foto tiap pemegang SUDAH menempel di record porsi (ListPaged men-JOIN
	// users — satu query per halaman, bukan N+1). Roster di bawah hanya diambil
	// sebagai fallback identitas untuk query yang tak menyertakan JOIN: satu
	// baris per anggota grup, bukan per porsi, jadi tak menumbuhkan query
	// mengikuti panjang halaman.
	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return nil, pagination.Meta{}, grouventity.RelaySlotsSummary{}, err
	}
	names := nameMap(membersRows)
	images := imageMap(membersRows)

	slots := make([]grouventity.RelaySlot, 0, len(records))
	sessions := s.newSessionReader(ctx, groupID, userID)
	for _, rec := range records {
		slots = append(slots, s.buildSlotWithHolder(rec, userID, names, images, sessions.resumeFor(rec), sessions.summaryFor(rec), loc))
	}

	return slots, pagination.NewMeta(params, total), summary, nil
}

// settleRelayDeadlines menandai porsi lewat hari giliran sebagai missed lalu
// membukanya untuk relay (BR-GROUP-9 tenggat, §10 butir 3). Best-effort: error
// hanya memengaruhi tampilan, bukan kebenaran data.
func (s *Service) settleRelayDeadlines(ctx context.Context, record repository.GroupRecord, loc *time.Location) {
	if !record.IsStarted {
		return
	}

	// Grup yang sudah selesai/arsip tidak lagi punya tenggat berjalan; status
	// porsinya dibekukan agar angka riwayat tidak bergerak setelah ditutup.
	if record.Status != "" && record.Status != grouventity.GroupStatusActive {
		return
	}

	yesterday := s.todayIn(loc)
	_ = s.relaySlots.SettleRelayDeadlines(ctx, record.ID, yesterday)
}

// upcomingSlots mengambil potongan giliran Detail (§10 butir 16):
//
//   - Potongan relaySlots: giliran-giliran MILIK SIAPA PUN, urut waktu global —
//     supaya layar menampilkan papan giliran GRUP. Porsi pemanggil yang lain
//     TIDAK menghabiskan kuota: kalau ikut, pemanggil dengan giliran padat akan
//     memakai seluruh kuota dan giliran anggota lain tak pernah tampil.
//   - MySlots: SELURUH giliran pemanggil yang belum tuntas dengan tanggal
//     <= hari ini (termasuk porsi pinjaman yang lewat tenggat), urut tanggal
//     menaik — porsi paling terlambat lebih dulu. Dipakai kartu "Giliranku".
//
// Mengembalikan potongan ([]RelaySlot) sekaligus mySlots ([]RelaySlot). MySlots
// dihitung terpisah dari kuota potongan, jadi tidak memakan tempat giliran grup.
// Porsi mendatang (tanggal > hari ini) TIDAK masuk MySlots — ada di relaySlots.
//
// Berbeda dari versi lama, kedua daftar diambil lewat query BER-LIMIT dan
// BER-FILTER (bukan menarik seluruh papan lalu memotong di memori):
//
//   - MySlots: porsi milik pemanggil sendiri yang belum tuntas & belum lewat
//     hari ini — difilter `assignee_id` di query, tanpa batas atas karena
//     jumlahnya memang kecil (giliran satu orang).
//   - relaySlots: potongan porsi yang belum tuntas pada/atau setelah hari ini
//     (kecuali porsi pemanggil yang lampau disajikan di MySlots), dibatasi
//     detailSlotCount+1 di query.
func (s *Service) upcomingSlots(ctx context.Context, groupID, userID string, loc *time.Location, names map[string]string, images map[string]*string) ([]grouventity.RelaySlot, []grouventity.RelaySlot) {
	today := s.todayIn(loc)
	sessions := s.newSessionReader(ctx, groupID, userID)

	// (1) MySlots: giliran pemanggil yang BELUM TUNTAS, date <= hari ini, urut
	// tanggal menaik (paling terlambat dulu).
	//
	//   - porsi 'done' (hari ini maupun lampau) → TIDAK ikut: mySlots adalah
	//     "yang masih harus kubaca", bukan riwayat.
	//   - date > hari ini (mendatang) → tidak ikut; porsi pemanggil mendatang
	//     disajikan di relaySlots.
	//
	// Filter `assignee_id` dikerjakan di query, jadi yang diambil hanya giliran
	// satu orang — bukan papan seluruh grup.
	mineOrders, err := s.relaySlots.ListMyPendingOnOrBefore(ctx, groupID, userID, today)
	if err != nil {
		s.logger.WarnContext(ctx, "list my pending slots for detail failed",
			"groupID", groupID, "userID", userID, "error", err)
		mineOrders = nil
	}

	mySlots := make([]grouventity.RelaySlot, 0, len(mineOrders))
	for _, rec := range mineOrders {
		mySlots = append(mySlots, s.buildSlotWithHolder(rec, userID, names, images, sessions.resumeFor(rec), sessions.summaryFor(rec), loc))
	}

	// (2) Potongan relaySlots: giliran HARI INI milik siapa pun + giliran orang
	// lain di hari berikutnya, urut waktu global. Porsi pemanggil yang lain tidak
	// menghabiskan kuota agar giliran anggota lain kebagian tempat.
	//
	// Semua kebutuhan potongan berasal dari query ber-LIMIT: porsi belum tuntas
	// pada/atau setelah hari ini (dibatasi) + porsi pemanggil mendatang sebagai
	// pelengkap. Keduanya berbentuk []RelaySlotRecord dengan batas baris, jadi
	// tak ada papan panjang yang dibawa ke memori.
	out := make([]grouventity.RelaySlot, 0, detailSlotCount+1)

	board, err := s.relaySlots.ListBoardOnOrAfter(ctx, groupID, userID, today, detailSlotQueryLimit)
	if err != nil {
		s.logger.WarnContext(ctx, "list board slots for detail failed",
			"groupID", groupID, "error", err)
		board = nil
	}

	for _, rec := range board {
		if len(out) >= detailSlotCount+1 {
			break
		}
		out = append(out, s.buildSlotWithHolder(rec, userID, names, images, sessions.resumeFor(rec), sessions.summaryFor(rec), loc))
	}

	// (3) Bila giliran grup masih kurang, lengkapi dari porsi MENDATANG milik
	// pemanggil (date > hari ini) — di sini ia memang bagian papan giliran grup.
	if len(out) < detailSlotCount+1 {
		mineUpcoming, err := s.relaySlots.ListMyUpcomingAfter(ctx, groupID, userID, today, detailSlotQueryLimit)
		if err != nil {
			s.logger.WarnContext(ctx, "list my upcoming slots for detail failed",
				"groupID", groupID, "userID", userID, "error", err)
			mineUpcoming = nil
		}

		for _, rec := range mineUpcoming {
			if len(out) >= detailSlotCount+1 {
				break
			}
			out = append(out, s.buildSlotWithHolder(rec, userID, names, images, sessions.resumeFor(rec), sessions.summaryFor(rec), loc))
		}
	}

	// Urutkan ulang berdasarkan waktu agar papan terbaca kronologis: porsi
	// hari ini tidak selalu paling awal bila ada giliran grup yang lebih dekat.
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Date != out[j].Date {
			return out[i].Date < out[j].Date
		}
		return out[i].DayNumber < out[j].DayNumber
	})

	return out, mySlots
}

// buildSlotWithHolder merakit porsi dengan nama & foto pemegangnya.
//
// resume & summary di-set di sini karena buildRelaySlot tak melakukan I/O dan
// karenanya tak bisa mencarinya sendiri. Lihat sessionReader.
//
// Identitas pemegang diambil dari record bila query porsi sudah membawanya
// (papan berpaginasi JOIN users → AssigneeName/AssigneeImage terisi), dan jatuh
// ke peta roster (names/images) untuk query yang tak menyertakan identitas.
func (s *Service) buildSlotWithHolder(rec repository.RelaySlotRecord, viewerUserID string, names map[string]string, images map[string]*string, resume *grouventity.VersePosition, summary *grouventity.RelaySlotSessionSummary, loc *time.Location) grouventity.RelaySlot {
	var holder slotHolder
	if rec.AssigneeID != nil {
		holder = holderIdentity(rec, names, images)
	}

	slot := s.buildRelaySlot(rec, viewerUserID, holder, loc)
	slot.ResumeFrom = resume
	slot.SessionSummary = summary
	return slot
}

// holderIdentity menyusun identitas pemegang dari record porsi. Nama & foto
// yang sudah menempel di record (hasil JOIN users pada query papan berpaginasi)
// diprioritaskan; bila record tak membawanya, ia jatuh ke peta roster yang
// dimuat pemanggil. Dengan begitu jalur ber-JOIN tak perlu roster sama sekali,
// sementara jalur lama tetap berfungsi tanpa query tambahan.
func holderIdentity(rec repository.RelaySlotRecord, names map[string]string, images map[string]*string) slotHolder {
	if rec.AssigneeID == nil {
		return slotHolder{}
	}

	holder := slotHolder{Name: names[*rec.AssigneeID], Image: images[*rec.AssigneeID]}
	if rec.AssigneeName != nil {
		holder.Name = *rec.AssigneeName
	}
	if rec.AssigneeImage != nil {
		holder.Image = rec.AssigneeImage
	}
	return holder
}

// sessionReader menyediakan turunan sesi untuk porsi-porsi dalam satu permintaan
// papan: posisi lanjut (resumeFrom) & ringkasan sesi (sessionSummary).
//
// Seluruh sesi grup dimuat SEKALI (satu query) lalu dibagi per porsi di memori.
// Ini menghindari N+1 — papan bisa memuat 20 porsi per halaman, sementara
// per-porsi query berarti 20 kali bolak-balik DB.
//
// Best-effort: kegagalan membaca sesi hanya menghilangkan resumeFrom/ringkasan,
// bukan menggagalkan tampilan papan (sejalan dengan settleRelayDeadlines).
type sessionReader struct {
	svc     *Service
	ctx     context.Context
	groupID string
	userID  string

	loaded bool
	bySlot map[string][]repository.SessionRecord
}

func (s *Service) newSessionReader(ctx context.Context, groupID, userID string) *sessionReader {
	return &sessionReader{
		svc:     s,
		ctx:     ctx,
		groupID: groupID,
		userID:  userID,
		bySlot:  map[string][]repository.SessionRecord{},
	}
}

// load memuat seluruh sesi grup sekali lalu mengelompokkannya per porsi.
func (r *sessionReader) load() {
	if r.loaded {
		return
	}
	r.loaded = true

	rows, err := r.svc.sessions.FindByGroup(r.ctx, r.groupID)
	if err != nil {
		// Biarkan bySlot kosong: turunan sesi hilang, papan tetap tampil.
		return
	}

	for _, row := range rows {
		r.bySlot[row.SlotID] = append(r.bySlot[row.SlotID], row)
	}
}

// resumeFor mengembalikan posisi lanjut porsi ini — HANYA bila porsi milik
// pemanggil. Porsi orang lain tak pernah memakai datanya: layar baca hanya butuh
// miliknya sendiri, dan ini mencegah progres anggota tanpa consent bocor.
func (r *sessionReader) resumeFor(rec repository.RelaySlotRecord) *grouventity.VersePosition {
	if rec.AssigneeID == nil || *rec.AssigneeID != r.userID {
		return nil
	}
	r.load()
	return resumeFromFor(rec.Status, r.bySlot[rec.ID])
}

// summaryFor merangkum sesi porsi ini — untuk SEMUA porsi, termasuk milik orang
// lain, karena ringkasan menggambarkan porsi (unit bacaan bersama), bukan
// aktivitas pribadi pemanggil.
//
// Satu pengecualian: ResumePosition di dalamnya hanya diisi bila porsi milik
// pemanggil — ia menyatakan seberapa jauh pembaca berhenti, sehingga tak boleh
// bocor ke anggota lain (BR-GROUP-1), sama seperti resumeFrom di level porsi.
func (r *sessionReader) summaryFor(rec repository.RelaySlotRecord) *grouventity.RelaySlotSessionSummary {
	r.load()
	isOwner := rec.AssigneeID != nil && *rec.AssigneeID == r.userID
	return sessionSummaryFor(rec.Status, isOwner, r.bySlot[rec.ID])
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

// nameMap meringkas roster untuk lookup nama.
func nameMap(rows []repository.MemberRow) map[string]string {
	out := make(map[string]string, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.Name
	}
	return out
}

// imageMap meringkas foto profil roster untuk lookup cepat saat merakit porsi
// pada jalur yang tak membawa identitas di record (mis. MySlots/Detail). Nil
// berarti anggota tak punya foto — klien menampilkan avatar inisial.
func imageMap(rows []repository.MemberRow) map[string]*string {
	out := make(map[string]*string, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.Image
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
