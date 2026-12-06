package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/timeutil"
)

// AnalyticsParams membawa navigasi rentang analitik grup: month/year memilih
// bulan consistency calendar (0/0 = bulan berjalan di zona host).
type AnalyticsParams struct {
	Month int
	Year  int
	// WeekStart memilih pekan untuk kartu aktivitas mingguan. Zero berarti
	// pekan lalu (bawaan). Nilai di luar rentang grup dijepit di usecase.
	WeekStart time.Time
}

// Analytics merakit Analitik grup (read-only, §6.14). Consent dijaga ketat:
// anggota tanpa consent membawa readings kosong + angka 0, dan bacaan pemegang
// tersembunyi tidak muncul di memberDetails siapa pun (BR-GROUP-1, §6.0.5).
// Rincian porsi per anggota TIDAK di sini — lihat MemberRelayAnalytics.
func (s *Service) Analytics(ctx context.Context, groupID, userID string, params AnalyticsParams) (grouventity.GroupAnalytics, error) {
	record, err := s.memberGroup(ctx, groupID, userID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}
	// Analitik hanya soal anggota aktif; undangan pending belum bagian grup.
	membersRows = activeMembers(membersRows)

	counts, err := s.relaySlots.CountByStatus(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	// Jumlah porsi "open" dihitung lewat agregat CountOpen — bukan dengan menarik
	// seluruh papan (ListByGroup) lalu menghitung flag OpenForRelay di memori.
	openCount, err := s.relaySlots.CountOpen(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	// Total porsi seluruh status — sumber penyebut persentase seri progres,
	// tanpa menarik seluruh papan.
	totalSlots := totalFromCounts(counts)

	// Agregat bacaan per anggota (total/done/ayat) dalam satu query — sumber
	// contributions & memberDetails, menggantikan scan papan + verseCount di Go.
	statsByAssignee, err := s.relaySlots.MemberReadingStats(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	// Tanggal unik bertuntas (streak) + agregat done/earliest (rata-rata per hari).
	doneDates, err := s.relaySlots.ListDoneDates(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}
	doneTotal, earliestDone, err := s.relaySlots.CountDoneAndEarliest(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	today := s.todayIn(loc)
	analytic := grouventity.GroupAnalytics{
		Progress:      []grouventity.ProgressPoint{},
		Slots:         slotBreakdown(counts, openCount),
		Contributions: []grouventity.MemberContribution{},
		MemberDetails: []grouventity.MemberDetail{},
	}

	// Rentang analitik. Grup yang sudah selesai atau diarsipkan memakai rentang
	// perjalanannya sendiri (mulai sampai target), bukan "sampai hari ini":
	// kalau tidak, hero dan bar tetap menunjuk hari ini meski grup sudah usai.
	// Grup aktif tetap memakai 30 titik terakhir yang berakhir di hari ini
	// (§10 butir 18).
	finished := record.Status == grouventity.GroupStatusCompleted || record.Status == grouventity.GroupStatusArchived
	rangeEnd := today
	rangeStart := rangeEnd.AddDate(0, 0, -(analyticsPointWindow - 1))

	if finished {
		rangeEnd = timeutil.DateOnly(record.TargetDate)
		if rangeEnd.After(today) {
			rangeEnd = today
		}

		// Grup bisa selesai lebih awal dari target: CompleteIfFinished berjalan
		// saat porsi terakhir tuntas. Kalau semua porsi memang tuntas, tanggal
		// tuntas terakhir itulah akhir sebenarnya, bukan target yang masih depan.
		if totalSlots > 0 && doneTotal >= totalSlots && len(doneDates) > 0 {
			rangeEnd = timeutil.DateOnly(doneDates[len(doneDates)-1])
			if rangeEnd.After(today) {
				rangeEnd = today
			}
		}

		rangeStart = timeutil.DateOnly(record.StartDate)
	} else if record.StartDate.After(rangeStart) {
		rangeStart = record.StartDate
	}

	// Data lama bisa punya start setelah target. Jangan pernah mengirim rentang
	// terbalik; titik tunggal lebih baik daripada tanggal yang saling mendahului.
	if rangeStart.After(rangeEnd) {
		rangeStart = rangeEnd
	}

	analytic.RangeStart = dateString(rangeStart)
	analytic.RangeEnd = dateString(rangeEnd)

	analytic.Progress, err = s.progressSeries(ctx, groupID, rangeStart, rangeEnd, totalSlots, membersRows)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	analytic.Contributions, analytic.MemberDetails, err = s.contributions(ctx, groupID, userID, membersRows, statsByAssignee, record.Status != "" && record.Status != grouventity.GroupStatusActive)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	analytic.CurrentStreak, analytic.LongestStreak = streak(doneDates, today)
	analytic.AveragePortionsPerDay = averagePerDay(doneTotal, earliestDone, today)

	// Blok meniru analitik personal (§6.0.4): prayer distribution & bar
	// mingguan dari sesi baca grup; calendar dari query month/year handler.
	dist, weekly, err := s.analyticsActivity(ctx, groupID, loc, today, record.StartDate, record.TargetDate, params.WeekStart)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}
	analytic.PrayerDistribution = dist
	analytic.WeeklyActivity = weekly

	month := params.Month
	year := params.Year
	analytic.Calendar, err = s.calendarActivity(ctx, groupID, loc, today, month, year)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	return analytic, nil
}

// slotBreakdown menghitung sebaran status porsi. "open" = porsi terbuka untuk
// relay (OpenForRelay, terlepas dari assignee — porsi lewat tenggat tetap
// memegang pemilik aslinya namun boleh diambil), terpisah dari status kolom
// (scheduled/taken/done/missed) (§6.0.5). open datang dari agregat CountOpen
// (bukan scan papan) supaya analytics tak perlu menarik seluruh porsi.
func slotBreakdown(counts map[grouventity.RelaySlotStatus]int, open int) grouventity.SlotBreakdown {
	return grouventity.SlotBreakdown{
		Done:      counts[grouventity.RelaySlotDone],
		Taken:     counts[grouventity.RelaySlotTaken],
		Scheduled: counts[grouventity.RelaySlotScheduled],
		Missed:    counts[grouventity.RelaySlotMissed],
		Open:      open,
	}
}

// progressSeries menyusun seri progres kolektif harian: persentase kumulatif
// porsi tuntas per hari, urut menaik, berakhir di rangeEnd (§6.0.5). total
// adalah jumlah seluruh porsi grup (dari agregat CountByStatus), bukan len dari
// papan penuh.
func (s *Service) progressSeries(ctx context.Context, groupID string, from, to time.Time, total int, members []repository.MemberRow) ([]grouventity.ProgressPoint, error) {
	if total == 0 {
		return []grouventity.ProgressPoint{}, nil
	}

	points, err := s.relaySlots.ListProgressPoints(ctx, groupID, from, to)
	if err != nil {
		return nil, err
	}

	// Kumulatif done per tanggal → persen.
	byDate := make(map[string]int, len(points))
	for _, p := range points {
		byDate[p.Date] = p.Done
	}

	series := make([]grouventity.ProgressPoint, 0, len(points))
	cumulative := 0
	for _, p := range points {
		cumulative += byDate[p.Date]
		percent := cumulative * 100 / total
		if percent > 100 {
			percent = 100
		}
		series = append(series, grouventity.ProgressPoint{Date: p.Date, Percent: percent})
	}

	return series, nil
}

// contributions merakit kontribusi & rincian bacaan per anggota. Urut roster,
// bukan peringkat (BR-GROUP-3). Anggota tanpa consent: kosong + angka 0.
// statsByAssignee adalah agregat bacaan per pemegang porsi (dari MemberReadingStats),
// bukan scan papan penuh.
func (s *Service) contributions(ctx context.Context, groupID, viewerID string, members []repository.MemberRow, statsByAssignee map[string]repository.MemberReadingStats, revealAll bool) ([]grouventity.MemberContribution, []grouventity.MemberDetail, error) {
	v := viewer{ID: viewerID, IsHost: groupIsHost(members, viewerID), RevealAll: revealAll}

	contributions := make([]grouventity.MemberContribution, 0, len(members))
	details := make([]grouventity.MemberDetail, 0, len(members))

	// Peta progres per anggota untuk Member.ProgressPercent. Sebelumnya peta
	// ini dikirim nil, sehingga semua kartu anggota di analitik menerima
	// progressPercent null dan UI menampilkannya sebagai 0% walau semua
	// porsinya tuntas.
	progressByAssignee := make(map[string]int, len(statsByAssignee))
	for assigneeID, stat := range statsByAssignee {
		if stat.Taken > 0 {
			progressByAssignee[assigneeID] = stat.Done * 100 / stat.Taken
		}
	}

	for _, member := range members {
		stat := statsByAssignee[member.UserID]
		done := stat.Done
		taken := stat.Taken
		versesRead := stat.VersesRead

		// Kontribusi membawa angka apa adanya; privasi ditangani saat merakit
		// MemberContribution (nama kosong bila tanpa consent sudah di member).
		// Host melihat semua: angka diisi walau anggota belum consent.
		memberView := buildMember(member, v, nil)
		if v.canSeeProgress(member.UserID, member.ProgressVisible) {
			memberView = buildMemberWithPercent(member, v, done, taken)
		}

		contributions = append(contributions, grouventity.MemberContribution{
			Member:        memberView,
			PortionsDone:  done,
			PortionsTaken: taken,
		})

		details = append(details, buildMemberDetail(member, v, progressByAssignee, taken, done, versesRead))
	}

	return contributions, details, nil
}

// groupIsHost melaporkan apakah pemanggil adalah host grup, diturunkan dari
// roster anggota (baris ber-role host). Dipakai analytics yang hanya menerima
// daftar anggota, bukan record grup.
func groupIsHost(members []repository.MemberRow, userID string) bool {
	for _, m := range members {
		if m.UserID == userID {
			return m.Role == grouventity.MemberRoleHost
		}
	}
	return false
}

// buildReading merakit satu bacaan dari porsi.
func buildReading(rec repository.RelaySlotRecord) grouventity.MemberReading {
	return grouventity.MemberReading{
		ID:         rec.ID,
		VerseRange: verseRangeLabel(rec.StartSurah, rec.StartAyah, rec.EndSurah, rec.EndAyah),
		Start:      versePosition(rec.StartSurah, rec.StartAyah),
		End:        versePosition(rec.EndSurah, rec.EndAyah),
		VerseCount: verseCount(rec),
		Status:     rec.Status,
		Date:       dateString(rec.ScheduledDate),
		TimeRange:  formatTimeRange(rec.SlotStart, rec.SlotEnd),
	}
}

// streak menghitung rentetan hari berturut-turut dengan ≥1 porsi tuntas dari
// tanggal unik bertuntas (doneDates, sudah urut naik & dedup oleh query).
func streak(doneDates []time.Time, today time.Time) (int, int) {
	longest := 0
	current := 0
	var prev time.Time
	for _, d := range doneDates {
		day := timeutil.DateOnly(d)
		if !prev.IsZero() && day.Equal(prev.AddDate(0, 0, 1)) {
			current++
		} else {
			current = 1
		}
		if current > longest {
			longest = current
		}
		prev = day
	}

	doneByDate := make(map[string]bool, len(doneDates))
	for _, d := range doneDates {
		doneByDate[dateString(d)] = true
	}

	// Rentetan berjalan: hari ini atau kemarin harus punya porsi tuntas.
	run := 0
	cursor := today
	if !doneByDate[dateString(today)] {
		cursor = today.AddDate(0, 0, -1)
	}
	for doneByDate[dateString(cursor)] {
		run++
		cursor = cursor.AddDate(0, 0, -1)
	}

	return run, longest
}

// averagePerDay menghitung rata-rata porsi tuntas per hari berjalan (§6.0.5)
// dari agregat done (jumlah porsi tuntas) + earliest (tanggal tuntas pertama).
func averagePerDay(done int, earliest, today time.Time) float64 {
	if done == 0 || earliest.IsZero() {
		return 0
	}

	days := int(timeutil.DateOnly(today).Sub(timeutil.DateOnly(earliest)).Hours()/24) + 1
	if days < 1 {
		days = 1
	}

	avg := float64(done) / float64(days)
	// Satu desimal.
	return float64(int(avg*10+0.5)) / 10
}

// totalFromCounts menjumlah seluruh nilai map sebaran status menjadi total porsi.
func totalFromCounts(counts map[grouventity.RelaySlotStatus]int) int {
	total := 0
	for _, n := range counts {
		total += n
	}
	return total
}
