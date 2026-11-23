package usecase

import (
	"fmt"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	quranpkg "qurafy-services/pkg/quran"
)

// memberPreviewLimit adalah berapa anggota yang ditampilkan sebagai cuplikan di
// kartu ringkas grup seperti GroupArchiveSummary — bukan roster penuh
// (docs/features/khatam-group.md §6.0.1, §6.15).
const memberPreviewLimit = 5

// detailSlotCount adalah berapa porsi giliran yang dikirim di potongan Detail
// (§10 butir 16): potongan giliran grup (milik siapa pun), urut kronologis.
// Terpisah dari GroupDetail.MySlots (array giliran pemanggil, tanpa kuota ini).
const detailSlotCount = 4

// detailSlotQueryLimit adalah batas baris yang diambil dari database untuk
// potongan papan giliran Detail. Diambil lebih banyak dari yang dikirim
// (detailSlotCount+1) karena sebagian baris bisa tersaring keluar — porsi
// pemanggil hari ini disajikan di MySlots, bukan di papan — sehingga kuota
// papan tetap terisi porsi anggota lain. Tetap sebuah angka KECIL: inilah yang
// membuat Detail tidak menarik seluruh papan.
const detailSlotQueryLimit = 40

// analyticsPointWindow adalah berapa titik progres harian terakhir (§10 butir 18).
const analyticsPointWindow = 30

// buildGroup merakit entity.Group untuk pemanggil tertentu. Nilai turunan
// (memberCount, collectiveProgressPercent, members, isHost) dihitung di sini
// supaya repository tetap murni persistence.
//
// progressMap membawa persentase progres per anggota (kunci = userID). Bila
// nil/kosong, anggota tidak menerima angka (progressPercent null) — lihat
// progressByUser() untuk cara menghitungnya. Aturan visibilitas (consent /
// host) tetap ditegakkan buildMemberFull.
//
// memberLimit membatasi panjang Group.Members: 0 = penuh (roster lengkap), >0 =
// cuplikan maksimal sebanyak itu (kartu ringkas). MemberCount tetap jumlah
// anggota AKTIF sebenarnya (undangan pending tidak dihitung), terlepas dari
// pemotongan roster.
func buildGroup(record repository.GroupRecord, v viewer, members []repository.MemberRow, progressPercent int, progressMap map[string]int, memberLimit int) grouventity.Group {
	membersOut := make([]grouventity.GroupMember, 0, len(members))
	for _, m := range members {
		if memberLimit > 0 && len(membersOut) >= memberLimit {
			break
		}
		membersOut = append(membersOut, buildMemberFull(m, v, progressMap))
	}

	status := record.Status
	if status == "" {
		status = grouventity.GroupStatusActive
	}

	return grouventity.Group{
		ID:                        record.ID,
		Name:                      record.Name,
		Mode:                      record.Mode,
		StartDate:                 record.StartDate.Format("2006-01-02"),
		TargetDate:                record.TargetDate.Format("2006-01-02"),
		ReadingRangeStart:         versePosition(record.RangeStartSurah, record.RangeStartAyah),
		MemberCount:               len(activeMembers(members)),
		CollectiveProgressPercent: progressPercent,
		Status:                    status,
		IsArchived:                record.Status == grouventity.GroupStatusArchived,
		IsHost:                    record.HostUserID == v.ID,
		IsStarted:                 record.IsStarted,
		IsStartLocked:             record.IsScheduled && !record.IsStarted,
		Members:                   membersOut,
	}
}

// requireActiveGroup menolak aksi tulis pada grup yang sudah completed/archived
// (D3/D4). Status kosong diperlakukan active demi kompatibilitas record lama.
func requireActiveGroup(record repository.GroupRecord) error {
	status := record.Status
	if status == "" {
		status = grouventity.GroupStatusActive
	}

	if status != grouventity.GroupStatusActive {
		return apperror.ErrGroupNotActive
	}

	return nil
}

// viewer adalah sudut pandang pemanggil saat merakit payload. IsHost membuka
// seluruh progres anggota: khusus host, tidak ada yang disembunyikan
// (docs/features/khatam-group.md §3 "Model Hak Akses"). Consent antar-anggota
// biasa (BR-GROUP-1) tetap berlaku; host dikecualikan.
type viewer struct {
	ID     string
	IsHost bool
	// RevealAll membuka progres seluruh anggota tanpa memandang consent.
	// Dipakai analitik grup yang sudah berakhir (completed/archived): datanya
	// historis dan read-only, jadi privasi progres tidak lagi relevan.
	RevealAll bool
}

// canSeeProgress mengembalikan benar bila pemanggil boleh melihat progres
// anggota tersebut: porsi itu MILIK PEMANGGIL SENDIRI (selalu boleh — consent
// mengatur apa yang orang LAIN lihat, bukan apa yang kita lihat tentang diri
// sendiri), ATAU anggota sudah consent, ATAU pemanggil adalah host.
//
// memberID wajib dikirim: tanpa itu, pemanggil yang memilih menyembunyikan
// progresnya sendiri akan ikut tertahan dan melihat angkanya sebagai null —
// padahal hanya orang lain yang boleh tertahan.
func (v viewer) canSeeProgress(memberID string, memberConsent bool) bool {
	if v.RevealAll {
		return true
	}
	if memberID != "" && memberID == v.ID {
		return true
	}
	return memberConsent || v.IsHost
}

// hasConsentWire melaporkan nilai `hasConsent` apa adanya untuk member ini.
// Host tetap menerima nilai asli anggota (bukan dipaksa true), agar klien bisa
// membedakan siapa yang sudah memberi consent; yang dibuka host adalah angka &
// namanya, bukan flag consentnya.
func (v viewer) hasConsentWire(memberConsent bool) bool {
	return memberConsent
}

// isActiveMember melaporkan apakah baris roster ini anggota aktif. Baris dengan
// status kosong dianggap aktif (kompatibilitas store lama/pengujian).
func isActiveMember(m repository.MemberRow) bool {
	return m.MembershipStatus == "" || m.MembershipStatus == grouventity.MembershipActive
}

// activeMembers menyaring hanya anggota aktif. Dipakai jalur yang menghitung
// porsi, progres, dan analitik: anggota `pending` (belum ACC) belum bagian grup
// sehingga tak boleh masuk perhitungan mana pun.
func activeMembers(rows []repository.MemberRow) []repository.MemberRow {
	out := make([]repository.MemberRow, 0, len(rows))
	for _, m := range rows {
		if isActiveMember(m) {
			out = append(out, m)
		}
	}
	return out
}

// buildMember merakit satu anggota. progressPercent diisi ketika consent ada
// ATAU pemanggil host (host melihat semua progres); tanpa itu nilai tetap nil
// sehingga wire shape mengirim `null`, bukan `0` (BR-GROUP-1, §6.0.2).
//
// Anggota `pending` (diundang, belum ACC) selalu tanpa progres: belum dianggap
// bagian grup. Statusnya diteruskan apa adanya agar klien menandainya "menunggu".
func buildMember(m repository.MemberRow, v viewer, progress *int) grouventity.GroupMember {
	status := m.MembershipStatus
	if status == "" {
		status = grouventity.MembershipActive
	}

	member := grouventity.GroupMember{
		ID:               m.UserID,
		Name:             m.Name,
		IsHost:           m.Role == grouventity.MemberRoleHost,
		IsMe:             m.UserID == v.ID,
		Image:            m.Image,
		MembershipStatus: status,
		HasConsent:       v.hasConsentWire(m.ProgressVisible),
	}

	if status == grouventity.MembershipActive && v.canSeeProgress(m.UserID, m.ProgressVisible) && progress != nil {
		p := *progress
		member.ProgressPercent = &p
	}

	return member
}

// buildMemberFull merakit anggota dari roster lengkap lengkap dengan progres
// pribadinya (dipakai Detail & riwayat). Roster untuk layar Detail boleh
// membawa progres; yang dilarang adalah urutan/peringkat (BR-GROUP-3).
func buildMemberFull(m repository.MemberRow, v viewer, progressByUser map[string]int) grouventity.GroupMember {
	var progress *int
	if p, ok := progressByUser[m.UserID]; ok {
		progress = &p
	}

	return buildMember(m, v, progress)
}

// buildMemberWithProgress merakit anggota dengan persentase progres dihitung
// dari porsi yang dipegangnya sendiri. Diisi bila consent ada ATAU pemanggil
// host; tanpa itu angka tetap nil (BR-GROUP-1).
func buildMemberWithProgress(m repository.MemberRow, v viewer, held []repository.RelaySlotRecord) grouventity.GroupMember {
	if !v.canSeeProgress(m.UserID, m.ProgressVisible) {
		return buildMember(m, v, nil)
	}

	done := 0
	total := len(held)
	for _, rec := range held {
		if rec.Status == grouventity.RelaySlotDone {
			done++
		}
	}

	percent := 0
	if total > 0 {
		percent = done * 100 / total
	}

	return buildMember(m, v, &percent)
}

// buildMemberWithPercent merakit anggota dengan persentase progres dari angka
// agregat done/total (bukan daftar porsi) — dipakai analytics yang mengambil
// agregat DB, bukan papan penuh.
func buildMemberWithPercent(m repository.MemberRow, v viewer, done, total int) grouventity.GroupMember {
	if !v.canSeeProgress(m.UserID, m.ProgressVisible) {
		return buildMember(m, v, nil)
	}

	percent := 0
	if total > 0 {
		percent = done * 100 / total
	}

	return buildMember(m, v, &percent)
}

// progressByUser menghitung persentase progres tiap pemegang porsi dari daftar
// porsi MENTAH: porsi `done` dibagi total porsi yang dipegangnya.
//
// Sejak progres roster dipindah ke agregat database (ProgressByAssignee /
// ProgressByAssigneeForGroupIDs), fungsi ini TIDAK dipakai jalur produksi mana
// pun. Ia tinggal sebagai ORACLE di tes: memStore memakai fungsi ini untuk
// meniru jawaban agregat, sehingga tes membuktikan agregat DB memberi angka yang
// sama persis dengan perhitungan papan penuh yang lama. Bila kelak keduanya
// harus berbeda, rumus di sini adalah sumber kebenaran yang mendokumentasikannya.
//
// Anggota hanya masuk peta bila ia pernah memegang porsi; anggota tanpa porsi
// sengaja tidak ada di peta agar buildMemberFull mengirim null, bukan 0 — angka
// 0 hanya bermakna bila suatu saat ia punya porsi dan belum menuntaskan satu pun.
//
// Peta ini menghitung angka APA ADANYA; penyaringan consent/host dilakukan
// buildMemberFull saat merakit member, bukan di sini.
func progressByUser(all []repository.RelaySlotRecord) map[string]int {
	done := make(map[string]int)
	total := make(map[string]int)
	for _, rec := range all {
		if rec.AssigneeID == nil {
			continue
		}
		total[*rec.AssigneeID]++
		if rec.Status == grouventity.RelaySlotDone {
			done[*rec.AssigneeID]++
		}
	}

	out := make(map[string]int, len(total))
	for userID, n := range total {
		if n > 0 {
			out[userID] = done[userID] * 100 / n
		}
	}
	return out
}

// buildMemberDetail merakit ringkasan satu anggota untuk analytics — TANPA
// daftar bacaan: rincian porsi dipindah ke endpoint
// GET /groups/{id}/analytics/relay/{userId} (MemberRelayAnalytics) supaya
// payload analitik tetap ringan. Anggota tanpa consent memakai angka 0 —
// kecuali pemanggil host, yang melihat semuanya (§6.0.5).
func buildMemberDetail(m repository.MemberRow, v viewer, progressByUser map[string]int, portionsTaken, portionsDone, versesRead int) grouventity.MemberDetail {
	member := buildMemberFull(m, v, progressByUser)

	if !v.canSeeProgress(m.UserID, m.ProgressVisible) {
		// Tanpa consent (dan bukan host, bukan diri sendiri): jangan bocorkan
		// angka apa pun.
		return grouventity.MemberDetail{
			Member:        member,
			PortionsDone:  0,
			PortionsTaken: 0,
			VersesRead:    0,
		}
	}

	return grouventity.MemberDetail{
		Member:        member,
		PortionsDone:  portionsDone,
		PortionsTaken: portionsTaken,
		VersesRead:    versesRead,
	}
}

// resolveGroupRangeStart menerjemahkan pilihan host (juz atau surah) menjadi
// posisi (surah, ayah) awal bacaan. Batas: juz 1..29 dan surah 1..78 (An-Naba),
// supaya porsi masih terbagi ke minimal dua juz/surah terakhir.
func resolveGroupRangeStart(juz, surah int) (int, int, error) {
	if juz < 0 || surah < 0 {
		return 0, 0, apperror.WithMessage(apperror.ErrGroupRangeInvalid, "startJuz and startSurah must be positive")
	}
	if juz > 0 && surah > 0 {
		return 0, 0, apperror.WithMessage(apperror.ErrGroupRangeInvalid, "provide either startJuz or startSurah, not both")
	}
	if juz > 29 {
		return 0, 0, apperror.WithMessage(apperror.ErrGroupRangeInvalid, "startJuz must be between 1 and 29")
	}
	if surah > 78 {
		return 0, 0, apperror.WithMessage(apperror.ErrGroupRangeInvalid, "startSurah must be between 1 and 78")
	}
	if juz > 0 {
		return quranpkg.JuzStart(juz)
	}
	if surah > 0 {
		return surah, 1, nil
	}
	return 1, 1, nil
}

// rangeStartGlobal mengembalikan indeks ayat global titik mulai bacaan grup.
// Record lama tanpa nilai (0) diperlakukan sebagai 1:1.
func rangeStartGlobal(surah, ayah int) (int, error) {
	if surah < 1 || ayah < 1 {
		return 1, nil
	}
	return quranpkg.GlobalVerseIndex(surah, ayah)
}

// versePosition merakit objek VersePosition dari (surah, ayah), menarik nama
// Latin & Arab, juz, dan halaman dari pkg/quran (§6.0.4).
func versePosition(surah, ayah int) *grouventity.VersePosition {
	if surah < 1 || ayah < 1 {
		return nil
	}

	meta := quranpkg.SurahByNumber(surah)
	idx, err := quranpkg.GlobalVerseIndex(surah, ayah)
	if err != nil {
		return nil
	}

	return &grouventity.VersePosition{
		Surah:           surah,
		Verse:           ayah,
		SurahNameID:     meta.NameEn,
		SurahNameArabic: meta.NameAr,
		Juz:             quranpkg.JuzForGlobalIndex(idx),
		Page:            quranpkg.PageForGlobalIndex(idx),
	}
}

// verseRangeLabel membentuk label siap tampil, mis. "Al-Baqarah 21 – 141" atau
// "An-Nas 1 – Al-Falaq 5" saat menyeberang surah.
func verseRangeLabel(startSurah, startAyah, endSurah, endAyah int) string {
	startName := quranpkg.SurahByNumber(startSurah).NameEn
	if startSurah == endSurah {
		return fmt.Sprintf("%s %d – %d", startName, startAyah, endAyah)
	}

	endName := quranpkg.SurahByNumber(endSurah).NameEn
	return fmt.Sprintf("%s %d – %s %d", startName, startAyah, endName, endAyah)
}

// slotHolder membawa identitas pemegang porsi yang sudah diselesaikan
// keterlihatannya: nama tampil dan foto profil (boleh nil). Dipakai
// buildRelaySlot agar perakitan porsi tak perlu I/O — pemanggil yang mengisi
// identitas ini dari query porsi (JOIN users) atau dari roster yang sudah ada.
type slotHolder struct {
	// Name adalah nama pemegang; kosong berarti tak ada nama untuk ditampilkan.
	// Porsi milik pemanggil sendiri tanpa nama masuk di sini juga (lihat build).
	Name string
	// Image adalah URL foto profil pemegang; nil bila tak ada foto.
	Image *string
}

// buildRelaySlot merakit satu porsi estafet untuk papan giliran (§6.0.3).
//
// Papan giliran TIDAK menegakkan consent privasi progres: identitas pemegang
// (object Member) selalu diisi begitu porsi punya pemegang, apa pun status
// consent-nya. Alasannya, papan ini hanya membawa "siapa memegang porsi kapan",
// bukan angka progres; gerbang consent tetap berlaku di endpoint yang membawa
// angka (detail anggota, analytics, riwayat sesi). Jadi `Member == nil` selalu
// berarti "belum dipegang", bukan "tersembunyi".
//
// viewerUserID adalah pemanggil: bila ia pemegang porsi ini, IsMe=true dan
// namanya "Kamu" bila nama tampil kosong.
//
// holder membawa nama + foto profil pemegang.
//
// today adalah tanggal hari ini dalam zona host (hasil s.todayIn(loc)) — dipakai
// menandai IsOverdue. loc menentukan zona saat menghitungnya.
func (s *Service) buildRelaySlot(rec repository.RelaySlotRecord, viewerUserID string, holder slotHolder, loc *time.Location) grouventity.RelaySlot {
	today := s.todayIn(loc)

	slot := grouventity.RelaySlot{
		ID:             rec.ID,
		DayNumber:      rec.DayNumber,
		Date:           rec.ScheduledDate.Format("2006-01-02"),
		TimeRange:      formatTimeRange(rec.SlotStart, rec.SlotEnd),
		VerseRange:     verseRangeLabel(rec.StartSurah, rec.StartAyah, rec.EndSurah, rec.EndAyah),
		Start:          versePosition(rec.StartSurah, rec.StartAyah),
		End:            versePosition(rec.EndSurah, rec.EndAyah),
		VerseCount:     verseCount(rec),
		Status:         rec.Status,
		IsOpenForRelay: rec.OpenForRelay,
		IsOverdue:      isOverdue(rec, today),
	}

	if rec.AssigneeID != nil {
		// Porsi milik pemanggil selalu dikenali sebagai miliknya sendiri.
		if viewerUserID != "" && *rec.AssigneeID == viewerUserID {
			slot.IsMe = true
			name := holder.Name
			if name == "" {
				name = "Kamu"
			}
			// Identitas pemegang: milik sendiri selalu terlihat. Porsi tanpa nama
			// di DB tetap dikenali lewat id & foto (nama label "Kamu").
			slot.Member = &grouventity.RelaySlotMember{ID: *rec.AssigneeID, Name: name, Image: holder.Image}
		} else {
			// Papan giliran tidak menegakkan consent privasi progres: identitas
			// pemegang selalu ditampilkan. Bila baris users hilang sehingga tak ada
			// nama, porsi tetap dikenali lewat id (member terisi dengan nama kosong).
			slot.Member = &grouventity.RelaySlotMember{ID: *rec.AssigneeID, Name: holder.Name, Image: holder.Image}
		}
	}

	// Normalisasi tombol "Ambil" di read model (tanpa mengubah kolom open_for_relay,
	// yang tetap menjadi sumber kebenaran untuk filter ?status=open & TakeRelaySlot):
	//   - porsi yang sudah 'done' tak pernah bisa diambil lagi;
	//   - porsi milik pemanggil sendiri (isMe) tak pernah menampilkan tombol
	//     "Ambil" — "membantu diri sendiri" tak masuk akal, dan TakeRelaySlot
	//     pun menolaknya (assignee_id IS DISTINCT FROM pengambil). Anggota lain
	//     tetap melihat isOpenForRelay:true untuk porsi lewat tenggat tersebut.
	if slot.Status == grouventity.RelaySlotDone || slot.IsMe {
		slot.IsOpenForRelay = false
	}

	return slot
}

// isOverdue melaporkan porsi yang sudah lewat hari gilirannya (scheduled_date <
// today) dan belum tuntas. Porsi tuntas tak pernah overdue — sudah selesai, tak
// ada tenggat yang dilewati.
func isOverdue(rec repository.RelaySlotRecord, today time.Time) bool {
	if rec.Status == grouventity.RelaySlotDone {
		return false
	}
	return rec.ScheduledDate.Before(today)
}

// verseCount menghitung jumlah ayat porsi dari indeks global.
func verseCount(rec repository.RelaySlotRecord) *int {
	startIdx, err := quranpkg.GlobalVerseIndex(rec.StartSurah, rec.StartAyah)
	if err != nil {
		return nil
	}
	endIdx, err := quranpkg.GlobalVerseIndex(rec.EndSurah, rec.EndAyah)
	if err != nil {
		return nil
	}
	if endIdx < startIdx {
		return nil
	}

	count := endIdx - startIdx + 1
	return &count
}

// resumeFromFor menghitung posisi lanjut sebuah porsi dari sesi-sesinya: ujung
// sesi TERJAUH + 1 ayat. Memakai nilai maksimum (bukan sesi terakhir) supaya
// definisi "sudah sampai mana" sama persis dengan aturan validasi kelanjutan di
// CreateGroupSession — satu definisi untuk seluruh sistem.
//
// Mengembalikan nil bila porsi sudah tuntas, bila belum ada sesi berakhir, atau
// bila lanjutannya melewati ayat terakhir Al-Qur'an.
//
// 'missed' TIDAK dianggap terminal: porsi lewat tenggat masih dipegang pemilik
// aslinya dan masih boleh dituntaskan lewat POST sesi. Bila ia di-null, mobile
// kehilangan posisi lanjut, membaca ulang dari awal, lalu tertolak validasi
// "start must continue after the previous session's end". Hanya 'done' yang
// benar-benar selesai.
func resumeFromFor(status grouventity.RelaySlotStatus, sessions []repository.SessionRecord) *grouventity.VersePosition {
	if status == grouventity.RelaySlotDone {
		return nil
	}

	maxEndIdx := 0
	for _, sess := range sessions {
		if sess.End == nil {
			continue
		}
		idx, err := quranpkg.GlobalVerseIndex(sess.End.Surah, sess.End.Verse)
		if err == nil && idx > maxEndIdx {
			maxEndIdx = idx
		}
	}

	if maxEndIdx == 0 {
		return nil
	}

	next := maxEndIdx + 1
	if next > quranpkg.TotalVerses {
		// Sudah ayat terakhir Al-Qur'an: tak ada lanjutan.
		return nil
	}

	surah, ayah, err := quranpkg.VerseFromGlobalIndex(next)
	if err != nil {
		return nil
	}

	return versePosition(surah, ayah)
}

// sessionSummaryFor merangkum sesi sebuah PORSI: jumlah sesi, total durasi,
// posisi terakhir yang dibaca, dan posisi lanjut bacanya. nil bila porsi belum
// punya sesi.
//
// Mencerminkan ComputeSessionSummary khatam individu (khatam/usecase/helper.go)
// supaya bentuknya seragam:
//   - durasi dijumlahkan; sesi tanpa durasi (0) tak merusak total.
//   - posisi diambil dari End sesi TERAKHIR yang punya End — bukan Start, bukan
//     yang terjauh. Sesi tanpa End (masih berjalan) tak menggeser posisi.
//   - ResumePosition memakai ujung TERJAUH + 1 (bukan sesi terakhir) agar
//     definisinya sama persis dengan ResumeFrom & sessionSummary personal.
//
// isOwner menentukan boleh-tidaknya ResumePosition diisi: ia menyatakan seberapa
// jauh PEMBACA berhenti, jadi hanya pemegang porsi sendiri yang boleh membacanya
// (BR-GROUP-1) — sepola dengan RelaySlot.ResumeFrom. Sesi porsi tetap dihitung
// untuk semua porsi karena ringkasan menggambarkan porsi (unit bacaan bersama),
// bukan aktivitas pribadi pemanggil.
func sessionSummaryFor(status grouventity.RelaySlotStatus, isOwner bool, sessions []repository.SessionRecord) *grouventity.RelaySlotSessionSummary {
	if len(sessions) == 0 {
		return nil
	}

	totalDuration := 0
	var lastRead *grouventity.VersePosition

	for _, sess := range sessions {
		totalDuration += sess.DurationSeconds
		if sess.End != nil {
			lastRead = sess.End
		}
	}

	// Delegasikan ke resumeFromFor, bukan menyalin ulang perhitungan ujung
	// terjauh: satu definisi "sudah sampai mana" untuk seluruh sistem. Ini
	// sekaligus mewarisi aturan status done → nil dan "sudah ayat terakhir" → nil.
	var resume *grouventity.VersePosition
	if isOwner {
		resume = resumeFromFor(status, sessions)
	}

	return &grouventity.RelaySlotSessionSummary{
		SessionCount:     len(sessions),
		TotalDuration:    grouventity.NewDuration(totalDuration),
		LastReadPosition: lastRead,
		ResumePosition:   resume,
	}
}

// formatTimeRange merender "05:00 – 14:00", atau string kosong bila jam tidak ada.
func formatTimeRange(start, end *time.Time) string {
	if start == nil || end == nil {
		return ""
	}

	return fmt.Sprintf("%s – %s", start.Format("15:04"), end.Format("15:04"))
}
