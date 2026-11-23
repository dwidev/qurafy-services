package usecase

import (
	"context"
	"strings"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

// CreateGroupInput adalah masukan pembuatan grup.
type CreateGroupInput struct {
	HostUserID    string
	Name          string
	Mode          string
	StartDate     time.Time
	TargetDate    time.Time
	Timezone      string
	InviteUserIDs []string
	// StartJuz / StartSurah memilih titik MULAI bacaan; sisa mushaf sampai
	// 114:6 dibagi ke porsi estafet. Isi salah satu saja (0 = tidak dipakai).
	// StartJuz maksimal 29, StartSurah maksimal 78 (An-Naba). Keduanya kosong =
	// seluruh mushaf (1:1).
	StartJuz   int
	StartSurah int
	// AutoJoin: bila true, pengguna di InviteUserIDs langsung jadi anggota AKTIF
	// (tanpa menekan Terima). Bila false (bawaan), mereka masuk sebagai undangan
	// pending sampai mereka ACC (§6.17).
	AutoJoin bool
}

// CreateGroup membuat grup mode estafet. Pembuat otomatis host & anggota ke-1.
// Grup lahir di ruang tunggu (isStarted:false): porsi belum dibagi sampai host
// menekan Start (§6.2, §6.5).
func (s *Service) CreateGroup(ctx context.Context, input CreateGroupInput) (grouventity.Group, error) {
	if input.HostUserID == "" {
		return grouventity.Group{}, apperror.ErrUnauthorized
	}

	name := strings.TrimSpace(input.Name)
	if name == "" {
		return grouventity.Group{}, apperror.ErrGroupNameRequired
	}

	// v1 hanya estafet. Mode apa pun selain estafet ditolak (§10 butir 7).
	if input.Mode == "" {
		input.Mode = string(grouventity.GroupModeEstafet)
	}
	if input.Mode != string(grouventity.GroupModeEstafet) {
		return grouventity.Group{}, apperror.ErrGroupModeUnsupported
	}

	// Zona host menentukan seluruh jadwal grup (jendela giliran 05:00–23:00 TZ
	// host) dan tersimpan PERMANEN — tak ada endpoint untuk mengubahnya. Karena
	// itu nilai tak valid ditolak di pintu masuk, bukan dibiarkan jatuh ke UTC
	// diam-diam: "WIB" yang lolos akan menggeser jadwal 7 jam tanpa peringatan.
	timezone := strings.TrimSpace(input.Timezone)
	if timezone == "" {
		timezone = timeutil.DefaultLocation().String()
	}
	if _, tzErr := time.LoadLocation(timezone); tzErr != nil {
		return grouventity.Group{}, apperror.WithMessage(
			apperror.ErrGroupTimezoneInvalid,
			"timezone must be an IANA name (e.g. Asia/Jakarta); got "+timezone,
		)
	}

	loc := loadTimezone(timezone)
	today := s.todayIn(loc)
	targetDate := timeutil.DateOnly(input.TargetDate)
	if !timeutil.AfterDate(targetDate, today) {
		return grouventity.Group{}, apperror.ErrGroupTargetDateInvalid
	}

	// Jadwal mulai: kosong = hari ini (perilaku lama, host bisa start kapan
	// saja). Tanggal ke depan = grup TERKUNCI sampai tanggal itu (mulai
	// otomatis, lazy saat dibaca). Tanggal lampau tidak masuk akal → tolak.
	startDate := today
	if !input.StartDate.IsZero() {
		startDate = timeutil.DateOnly(input.StartDate)
		if timeutil.BeforeDate(startDate, today) {
			return grouventity.Group{}, apperror.ErrGroupStartDateInvalid
		}
	}
	// Mulai harus sebelum target, kalau tidak tak ada hari untuk dijadwalkan.
	if !timeutil.BeforeDate(startDate, targetDate) {
		return grouventity.Group{}, apperror.ErrGroupTargetDateInvalid
	}

	// Pembuat belum boleh punya keanggotaan aktif (satu grup aktif per pengguna,
	// §1). Dicek SEBELUM kuota host agar grup lama yang targetDate-nya sudah
	// lewat ditutup lebih dulu — kalau tidak, ia tetap dihitung sebagai grup
	// aktif dan host Free terkunci dari membuat grup baru.
	_, activeFound, mErr := s.activeMembership(ctx, input.HostUserID)
	if mErr != nil {
		return grouventity.Group{}, mErr
	}

	// Kuota host: Free 1 grup, Pro bebas (BR-GROUP-7). Hosted-by count, bukan
	// keanggotaan; host Pro boleh mengelola beberapa grup (§4).
	limits, err := s.limitsFor(ctx, input.HostUserID)
	if err != nil {
		return grouventity.Group{}, err
	}

	if limits.GroupHostMaxGroups > 0 {
		hosted, cErr := s.groups.CountActiveHostedBy(ctx, input.HostUserID)
		if cErr != nil {
			return grouventity.Group{}, cErr
		}
		if hosted+1 > limits.GroupHostMaxGroups {
			return grouventity.Group{}, apperror.ErrGroupHostLimitExceeded
		}
	}

	if activeFound {
		return grouventity.Group{}, apperror.WithMessage(apperror.ErrGroupHostLimitExceeded, "you are already an active member of a group")
	}

	invitees := dedupeIDs(input.InviteUserIDs, input.HostUserID)

	// Titik mulai bacaan: dari juz, dari surah, atau seluruh mushaf.
	rangeStartSurah, rangeStartAyah, rErr := resolveGroupRangeStart(input.StartJuz, input.StartSurah)
	if rErr != nil {
		return grouventity.Group{}, rErr
	}

	// autoJoin: pengguna yang diundang langsung jadi anggota AKTIF. Peserta aktif
	// memesan slot, jadi dua penjagaan berlaku yang tidak berlaku untuk pending:
	//
	//  1. Kandidat yang SEDANG aktif di grup lain dilewati TOTAL — tak aktif, tak
	//     pending. Satu grup aktif per pengguna (§1); memaksa mereka masuk akan
	//     melanggar partial unique index. Status ini di luar kendali host, jadi
	//     bukan alasan menggagalkan create.
	//  2. Kalau sisa kandidat melebihi kapasitas paket (host + autoJoin), SELURUH
	//     create ditolak GROUP_FULL. Ini kesalahan host yang bisa dicegah, jadi
	//     lebih baik tegas daripada diam-diam memotong undangan.
	var autoJoinIDs []string
	var skippedIDs []string
	if input.AutoJoin && len(invitees) > 0 {
		alreadyActive, aErr := s.members.ListActiveUserIDsAmong(ctx, invitees)
		if aErr != nil {
			return grouventity.Group{}, aErr
		}

		taken := make(map[string]bool, len(alreadyActive))
		for _, id := range alreadyActive {
			taken[id] = true
			skippedIDs = append(skippedIDs, id)
		}

		for _, id := range invitees {
			if !taken[id] {
				autoJoinIDs = append(autoJoinIDs, id)
			}
		}

		// +1 untuk host, yang selalu anggota aktif pertama.
		if limits.GroupMaxMembers > 0 && 1+len(autoJoinIDs) > limits.GroupMaxMembers {
			return grouventity.Group{}, apperror.ErrGroupFull
		}
	}

	// Dijadwalkan = startDate benar-benar di depan relatif hari ini (zona host).
	// Penanda NIAT ini disimpan agar auto-start tak keliru menjalankan grup
	// "mulai hari ini" setelah tanggalnya tiba (keduanya jadi start_date hari ini).
	isScheduled := startDate.After(s.todayIn(loadTimezone(timezone)))

	// Awal grup = startDate terpilih (hari ini bila tak dipilih). Porsi dihitung
	// relatif ke titik ini saat Start — baik start manual maupun otomatis.
	var created repository.GroupRecord
	err = s.tx.RunInTx(ctx, func(tx repository.GroupTx) error {
		group, cErr := tx.CreateGroup(ctx, input.HostUserID, name, grouventity.GroupMode(input.Mode), timezone, startDate, targetDate, isScheduled, rangeStartSurah, rangeStartAyah)
		if cErr != nil {
			return cErr
		}

		if _, mErr := tx.CreateMember(ctx, group.ID, input.HostUserID, grouventity.MemberRoleHost, grouventity.DefaultProgressVisible); mErr != nil {
			return mErr
		}

		// autoJoin: jadikan anggota aktif di dalam transaksi yang sama, agar grup
		// tak pernah tampil dengan anggota yang setengah masuk.
		for _, id := range autoJoinIDs {
			if aErr := activateMemberTx(ctx, tx, group.ID, id); aErr != nil {
				return aErr
			}
		}

		created = group
		return nil
	})
	if err != nil {
		return grouventity.Group{}, err
	}

	// Undangan awal: kode + tautan hidup sampai startDate+7 hari (§10 butir 4).
	if _, iErr := s.ensureInvite(ctx, created); iErr != nil {
		return grouventity.Group{}, iErr
	}

	// Undang pengguna awal. Bila autoJoin true:
	//  - yang berhasil di-auto-join SUDAH jadi anggota aktif — jangan diundang lagi;
	//  - yang DILEWATI (sudah bergrup aktif) tidak diproses sama sekali.
	// Sisanya (autoJoin false, atau kandidat yang lolos) masuk sebagai anggota
	// PENDING: host menunggu tiap orang menekan Terima (§6.17). Kegagalan satu
	// undangan tidak menggagalkan pembuatan grup: grup sudah ada, undangan menyusul.
	pendingTargets := invitees
	if len(autoJoinIDs) > 0 || len(skippedIDs) > 0 {
		drop := make(map[string]bool, len(autoJoinIDs)+len(skippedIDs))
		for _, id := range autoJoinIDs {
			drop[id] = true
		}
		for _, id := range skippedIDs {
			drop[id] = true
		}
		pendingTargets = make([]string, 0, len(invitees))
		for _, id := range invitees {
			if !drop[id] {
				pendingTargets = append(pendingTargets, id)
			}
		}
	}
	for _, userID := range pendingTargets {
		if inviteErr := s.inviteMember(ctx, created, userID); inviteErr != nil {
			// Grup sudah dibuat; satu undangan yang gagal tidak membatalkannya,
			// tetapi host harus bisa melihat siapa yang tidak terundang.
			s.logger.ErrorContext(ctx, "invite initial member failed",
				"group_id", created.ID,
				"invitee_id", userID,
				"error", inviteErr,
			)
		}
	}

	return s.groupViewFor(ctx, created, input.HostUserID)
}

// activateMemberTx menjadikan userID anggota AKTIF di grup dalam transaksi yang
// sudah terbuka (dipakai autoJoin create). Tiga bentuk baris keanggotaan mungkin
// ada karena UNIQUE(group_id, user_id) menyimpan baris lama (pola sama seperti
// Join, §6.8):
//
//   - belum ada        → sisipkan anggota baru
//   - 'left'           → reaktivasi baris yang sama
//   - 'active'         → idempoten, tak ada yang perlu diubah
//   - 'pending'        → angkat jadi aktif (tak seharusnya muncul di jalur create,
//     tapi ditangani agar aman)
func activateMemberTx(ctx context.Context, tx repository.GroupTx, groupID, userID string) error {
	existing, found, err := tx.FindMembershipTx(ctx, groupID, userID)
	if err != nil {
		return err
	}

	switch {
	case !found:
		if _, cErr := tx.CreateMember(ctx, groupID, userID, grouventity.MemberRoleMember, grouventity.DefaultProgressVisible); cErr != nil {
			return cErr
		}
	case existing.MembershipStatus == grouventity.MembershipPending:
		if _, ok, aErr := tx.AcceptPendingTx(ctx, groupID, userID); aErr != nil {
			return aErr
		} else if !ok {
			return apperror.ErrInviteCodeNotFound
		}
	case existing.MembershipStatus == grouventity.MembershipLeft:
		if _, ok, rErr := tx.ReactivateLeftTx(ctx, groupID, userID); rErr != nil {
			return rErr
		} else if !ok {
			return apperror.ErrInviteCodeNotFound
		}
	default:
		// Sudah aktif — idempoten.
	}

	return nil
}

// groupViewFor merakit Group lengkap untuk seorang pemanggil (roster + progres).
// Group.Members diisi PENUH: layar yang memakai Group dari sini (/me, Detail,
// History detail) memang butuh roster lengkap.
func (s *Service) groupViewFor(ctx context.Context, record repository.GroupRecord, viewerID string) (grouventity.Group, error) {
	members, err := s.members.ListActive(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}

	percent, err := s.collectivePercent(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}

	progress, err := s.rosterProgress(ctx, record)
	if err != nil {
		return grouventity.Group{}, err
	}

	v := viewer{ID: viewerID, IsHost: record.HostUserID == viewerID}

	return buildGroup(record, v, members, percent, progress, 0), nil
}

// rosterProgress menghasilkan peta progres per-anggota (kunci = userID) untuk
// sebuah grup, dari AGREGAT di database — satu baris per pemegang porsi, bukan
// satu baris per porsi. Jalur ini dipakai layar yang hanya butuh angkanya
// (/groups/me, Detail, HistoryDetail), sehingga tidak perlu menarik seluruh
// papan: grup dengan ratusan porsi tetap terlayani oleh segelintir baris.
//
// Grup yang belum berjalan belum punya porsi → peta nil (semua progres null),
// tanpa menyentuh database.
func (s *Service) rosterProgress(ctx context.Context, record repository.GroupRecord) (map[string]int, error) {
	if !record.IsStarted {
		return nil, nil
	}

	return s.relaySlots.ProgressByAssignee(ctx, record.ID)
}

// groupViewWithMembers merakit Group memakai daftar anggota yang SUDAH diambil
// pemanggil — menghindari query roster kedua saat pemanggil butuh barisnya juga
// (mis. Detail yang perlu consent/name map). Group.Members diisi penuh.
//
// progressMap membawa persentase progres per anggota; pemanggil yang sudah
// menghitungnya boleh meneruskannya agar tak ada query kedua. Bila nil, progres
// dihitung lewat agregat ProgressByAssignee (bukan seluruh papan).
func (s *Service) groupViewWithMembers(ctx context.Context, record repository.GroupRecord, viewerID string, members []repository.MemberRow, progressMap map[string]int) (grouventity.Group, error) {
	percent, err := s.collectivePercent(ctx, record.ID)
	if err != nil {
		return grouventity.Group{}, err
	}

	if progressMap == nil {
		progressMap, err = s.rosterProgress(ctx, record)
		if err != nil {
			return grouventity.Group{}, err
		}
	}

	v := viewer{ID: viewerID, IsHost: record.HostUserID == viewerID}

	return buildGroup(record, v, members, percent, progressMap, 0), nil
}

// collectivePercent menghitung progres kolektif = porsi tuntas / total porsi.
func (s *Service) collectivePercent(ctx context.Context, groupID string) (int, error) {
	counts, err := s.relaySlots.CountByStatus(ctx, groupID)
	if err != nil {
		return 0, err
	}

	total := 0
	done := 0
	for status, n := range counts {
		total += n
		if status == grouventity.RelaySlotDone {
			done = n
		}
	}

	if total == 0 {
		return 0, nil
	}

	return done * 100 / total, nil
}

// ensureInvite memastikan grup punya undangan aktif; tanpa invite, grup tetap
// sah (host dapat membukanya lagi), jadi kegagalan tidak fatal di jalur lihat.
func (s *Service) ensureInvite(ctx context.Context, record repository.GroupRecord) (repository.InviteRecord, error) {
	if existing, found, err := s.invites.FindLatestByGroup(ctx, record.ID); err != nil {
		return repository.InviteRecord{}, err
	} else if found {
		return existing, nil
	}

	code, token, err := s.newInviteCode()
	if err != nil {
		return repository.InviteRecord{}, err
	}

	// expires_at diisi sebagai arsip/informasi tabel, BUKAN sumber validUntil —
	// itu dihitung live dari start_date saat response (lihat Service.inviteView).
	// Nilai di sini memakai rumus yang sama (inviteWindowEnd) supaya baris baru
	// tak langsung basi; tetapi start_date final baru ditetapkan saat grup start
	// (StartKhatamGroupAt), jadi kolom ini memang tak bisa dipercaya sebagai batas.
	expires := s.inviteWindowEnd(record)

	return s.invites.Create(ctx, record.ID, code, hashToken(token), expires)
}

// inviteWindowEnd mengembalikan batas window join: instan terakhir yang MASIH
// diterima join — akhir hari lokal host pada hari terakhir yang lolos (§5.2).
// Satu-satunya rumus batas window, diturunkan dari joinWindowEndDay, dipakai
// oleh validUntil (display) maupun konsisten dengan penegakan join.
func (s *Service) inviteWindowEnd(record repository.GroupRecord) time.Time {
	loc := loadTimezone(record.HostTimezone)

	// Akhir hari (23:59:59 lokal host) pada hari terakhir yang lolos.
	y, m, d := s.joinWindowEndDay(record).Date()
	endOfDay := time.Date(y, m, d, 23, 59, 59, 0, loc)

	return endOfDay.UTC()
}

// inviteMember menambahkan undangan PENDING untuk userID. Berbeda dari tambah
// anggota langsung: yang diundang belum jadi anggota aktif sampai ia menekan
// Terima (§6.17). Karena pending tidak memesan slot, kapasitas TIDAK dicek di
// sini — dicek ulang saat ACC. Yang dicek: user belum jadi anggota (aktif atau
// pending) di grup ini, agar tak ada undangan ganda.
func (s *Service) inviteMember(ctx context.Context, record repository.GroupRecord, userID string) error {
	if userID == record.HostUserID {
		return nil
	}

	if _, found, err := s.members.Find(ctx, record.ID, userID); err != nil {
		return err
	} else if found {
		// Sudah ada baris (aktif, pending, atau keluar) — jangan undang ulang.
		return nil
	}

	_, err := s.members.CreatePending(ctx, record.ID, userID, grouventity.DefaultProgressVisible, s.clock())
	return err
}

// dedupeIDs membuang host & duplikat dari daftar undangan.
func dedupeIDs(ids []string, hostID string) []string {
	seen := map[string]bool{hostID: true}
	out := make([]string, 0, len(ids))

	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}

	return out
}

// dedupeIDsWithSelf mengembalikan daftar ID unik yang SELALU memuat selfID
// (dipakai untuk mengecualikan pemanggil dari hasil pencarian), sambil membuang
// duplikat & entri kosong.
func dedupeIDsWithSelf(ids []string, selfID string) []string {
	out := make([]string, 0, len(ids)+1)
	seen := map[string]bool{}

	for _, id := range append([]string{selfID}, ids...) {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}

	return out
}
