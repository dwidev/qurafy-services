package usecase

import (
	"context"
	"sort"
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

	all, err := s.relaySlots.ListByGroup(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	counts, err := s.relaySlots.CountByStatus(ctx, groupID)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	today := s.todayIn(loc)
	analytic := grouventity.GroupAnalytics{
		Progress:      []grouventity.ProgressPoint{},
		Slots:         slotBreakdown(all, counts),
		Contributions: []grouventity.MemberContribution{},
		MemberDetails: []grouventity.MemberDetail{},
	}

	// Rentang analitik: 30 titik terakhir yang berakhir di hari ini (§10 butir 18).
	rangeEnd := today
	rangeStart := today.AddDate(0, 0, -(analyticsPointWindow - 1))
	if record.StartDate.After(rangeStart) {
		rangeStart = record.StartDate
	}

	analytic.RangeStart = dateString(rangeStart)
	analytic.RangeEnd = dateString(rangeEnd)

	analytic.Progress, err = s.progressSeries(ctx, groupID, rangeStart, rangeEnd, all, membersRows)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	analytic.Contributions, analytic.MemberDetails, err = s.contributions(ctx, groupID, userID, membersRows, all)
	if err != nil {
		return grouventity.GroupAnalytics{}, err
	}

	analytic.CurrentStreak, analytic.LongestStreak = streak(all, today)
	analytic.AveragePortionsPerDay = averagePerDay(all, today)

	// Blok meniru analitik personal (§6.0.4): prayer distribution & bar
	// mingguan dari sesi baca grup; calendar dari query month/year handler.
	dist, weekly, err := s.analyticsActivity(ctx, groupID, loc, today)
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
// (scheduled/running/done/missed) (§6.0.5).
func slotBreakdown(all []repository.RelaySlotRecord, counts map[grouventity.RelaySlotStatus]int) grouventity.SlotBreakdown {
	breakdown := grouventity.SlotBreakdown{
		Done:      counts[grouventity.RelaySlotDone],
		Running:   counts[grouventity.RelaySlotRunning],
		Scheduled: counts[grouventity.RelaySlotScheduled],
		Missed:    counts[grouventity.RelaySlotMissed],
	}

	for _, rec := range all {
		if rec.OpenForRelay {
			breakdown.Open++
		}
	}

	return breakdown
}

// progressSeries menyusun seri progres kolektif harian: persentase kumulatif
// porsi tuntas per hari, urut menaik, berakhir di rangeEnd (§6.0.5).
func (s *Service) progressSeries(ctx context.Context, groupID string, from, to time.Time, all []repository.RelaySlotRecord, members []repository.MemberRow) ([]grouventity.ProgressPoint, error) {
	total := len(all)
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
func (s *Service) contributions(ctx context.Context, groupID, viewerID string, members []repository.MemberRow, all []repository.RelaySlotRecord) ([]grouventity.MemberContribution, []grouventity.MemberDetail, error) {
	v := viewer{ID: viewerID, IsHost: groupIsHost(members, viewerID)}

	byAssignee := make(map[string][]repository.RelaySlotRecord)
	for _, rec := range all {
		if rec.AssigneeID == nil {
			continue
		}
		byAssignee[*rec.AssigneeID] = append(byAssignee[*rec.AssigneeID], rec)
	}

	contributions := make([]grouventity.MemberContribution, 0, len(members))
	details := make([]grouventity.MemberDetail, 0, len(members))

	for _, member := range members {
		held := byAssignee[member.UserID]

		done := 0
		taken := len(held)
		versesRead := 0

		for _, rec := range held {
			if rec.Status == grouventity.RelaySlotDone {
				done++
			}
			if v := verseCount(rec); v != nil {
				versesRead += *v
			}
		}

		// Kontribusi membawa angka apa adanya; privasi ditangani saat merakit
		// MemberContribution (nama kosong bila tanpa consent sudah di member).
		// Host melihat semua: angka diisi walau anggota belum consent.
		memberView := buildMember(member, v, nil)
		if v.canSeeProgress(member.UserID, member.ProgressVisible) {
			memberView = buildMemberWithProgress(member, v, held)
		}

		contributions = append(contributions, grouventity.MemberContribution{
			Member:        memberView,
			PortionsDone:  done,
			PortionsTaken: taken,
		})

		details = append(details, buildMemberDetail(member, v, nil, taken, done, versesRead))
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

// streak menghitung rentetan hari berturut-turut dengan ≥1 porsi tuntas.
// Satu hari bisa punya beberapa porsi tuntas: tanggal dideduplikasi dulu, kalau
// tidak, tanggal kembar akan memutus penghitungan rentetan terpanjang.
func streak(all []repository.RelaySlotRecord, today time.Time) (int, int) {
	doneByDate := map[string]bool{}
	seen := map[string]bool{}
	dates := make([]time.Time, 0, len(all))
	for _, rec := range all {
		if rec.Status != grouventity.RelaySlotDone {
			continue
		}
		key := dateString(rec.ScheduledDate)
		doneByDate[key] = true
		if seen[key] {
			continue
		}
		seen[key] = true
		dates = append(dates, timeutil.DateOnly(rec.ScheduledDate))
	}
	sort.Slice(dates, func(i, j int) bool { return dates[i].Before(dates[j]) })

	longest := 0
	current := 0
	var prev time.Time
	for _, d := range dates {
		if !prev.IsZero() && d.Equal(prev.AddDate(0, 0, 1)) {
			current++
		} else {
			current = 1
		}
		if current > longest {
			longest = current
		}
		prev = d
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

// averagePerDay menghitung rata-rata porsi tuntas per hari berjalan (§6.0.5).
func averagePerDay(all []repository.RelaySlotRecord, today time.Time) float64 {
	done := 0
	earliest := time.Time{}
	for _, rec := range all {
		if rec.Status != grouventity.RelaySlotDone {
			continue
		}
		done++
		d := timeutil.DateOnly(rec.ScheduledDate)
		if earliest.IsZero() || d.Before(earliest) {
			earliest = d
		}
	}

	if done == 0 || earliest.IsZero() {
		return 0
	}

	days := int(timeutil.DateOnly(today).Sub(earliest).Hours()/24) + 1
	if days < 1 {
		days = 1
	}

	avg := float64(done) / float64(days)
	// Satu desimal.
	return float64(int(avg*10+0.5)) / 10
}
