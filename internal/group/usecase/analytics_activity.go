package usecase

import (
	"context"
	"time"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/repository"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/timeutil"
)

var indonesianDaysShort = []string{"Sen", "Sel", "Rab", "Kam", "Jum", "Sab", "Min"}

var indonesianFullMonths = []string{
	"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
	"Juli", "Agustus", "September", "Oktober", "November", "Desember",
}

// analyticsDistributionDays adalah jendela retrospektif (hari) untuk prayer
// distribution & aktivitas mingguan grup — sama dengan batas atas analitik
// personal (maxDays). Cukup lebar untuk menangkap ritme baca kolektif tanpa
// menarik seluruh sesi sejak grup berdiri.
const analyticsDistributionDays = 90

// analyticsActivity melengkapi analitik grup dengan tiga blok yang bentuknya
// meniru analitik personal (§6.0.4): prayer distribution kolektif, aktivitas
// mingguan (menit/hari), dan consistency calendar bulanan.
//
// Sumber datanya SESI BACA GRUP (group_sessions) saja — bukan rollup pribadi
// user_daily_reading_stats — supaya angkanya murni aktivitas di grup ini.
// Semuanya kolektif: durasi seluruh anggota dijumlahkan per hari/interval.
// Sesi diambil dalam jendela [today-90d, besok) sehingga query tak membengkak
// seiring umur grup.
func (s *Service) analyticsActivity(
	ctx context.Context,
	groupID string,
	loc *time.Location,
	today, startDate, targetDate, requested time.Time,
) (grouventity.PrayerDistribution, grouventity.WeeklyActivityGroup, error) {
	dist := grouventity.PrayerDistribution{}

	monday := selectedWeekMonday(today, startDate, targetDate, requested)

	// Jendela sesi harus mencakup pekan yang diminta walau pekan itu lebih tua
	// dari 90 hari; kalau tidak, geser ke pekan lama mengembalikan 0 menit.
	from := today.AddDate(0, 0, -(analyticsDistributionDays - 1))
	if monday.Before(from) {
		from = monday
	}

	to := today.AddDate(0, 0, 1)
	if weekEnd := monday.AddDate(0, 0, 7); weekEnd.After(to) {
		to = weekEnd
	}

	sessions, err := s.sessions.FindByGroupRange(ctx, groupID, from, to)
	if err != nil {
		return dist, grouventity.WeeklyActivityGroup{}, err
	}

	// Distribusi sholat tetap 90 hari, titik. Jendela sesi di atas sengaja
	// dilebarkan untuk pekan yang diminta, jadi baris di luar jendela tetap
	// masuk secondsByDate (untuk bar mingguan) tetapi tidak boleh menyentuh dist.
	distFrom := today.AddDate(0, 0, -(analyticsDistributionDays - 1))
	distTo := today.AddDate(0, 0, 1)

	// Kumulatif detik per tanggal (zona host) dan per interval sholat.
	secondsByDate := make(map[string]int, len(sessions))
	for _, sess := range sessions {
		startedAt := sess.StartedAt
		if startedAt.IsZero() {
			startedAt = sess.CreatedAt
		}

		// Tanggal dihitung di ZONA HOST: sesi dini hari lokal (mis. 00:30 WIB =
		// 17:30 UTC hari sebelumnya) harus masuk hari lokalnya, bukan hari UTC.
		// Sebelumnya memakai startedAt apa adanya (UTC) — bar mingguan & calendar
		// bisa salah hari dibanding distribusi sholat yang sudah memakai loc.
		local := startedAt.In(loc)
		secondsByDate[dateString(local)] += sess.DurationSeconds

		localDate := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
		if localDate.Before(distFrom) || !localDate.Before(distTo) {
			continue
		}

		key := timeutil.PrayerWindowKey(startedAt, loc)
		switch key {
		case "subuh":
			dist.Subuh += sess.DurationSeconds
		case "dhuha":
			dist.Dhuha += sess.DurationSeconds
		case "dzuhur":
			dist.Dzuhur += sess.DurationSeconds
		case "ashar":
			dist.Ashar += sess.DurationSeconds
		case "maghrib":
			dist.Maghrib += sess.DurationSeconds
		case "isya":
			dist.Isya += sess.DurationSeconds
		default:
			dist.Night += sess.DurationSeconds
		}
	}

	totalSeconds := dist.Subuh + dist.Dhuha + dist.Dzuhur + dist.Ashar + dist.Maghrib + dist.Isya + dist.Night
	// Total memakai pembulatan yang SAMA dengan bar mingguan/calendar (lewat
	// NewDuration), supaya "Durasi baca" dan bar tak pernah berbeda.
	dist.Total = grouventity.NewDuration(totalSeconds)
	dist.PrimeTimeWindow = primeWindow(dist)

	weekly := weeklyActivity(monday, today, secondsByDate)
	return dist, weekly, nil
}

// primeWindow memilih label interval dengan durasi terbesar. Semua nol → kosong.
func primeWindow(dist grouventity.PrayerDistribution) string {
	type seg struct {
		key string
		sec int
	}
	segs := []seg{
		{"subuh", dist.Subuh}, {"dhuha", dist.Dhuha}, {"dzuhur", dist.Dzuhur},
		{"ashar", dist.Ashar}, {"maghrib", dist.Maghrib}, {"isya", dist.Isya},
		{"night", dist.Night},
	}

	best := ""
	max := -1
	for _, s := range segs {
		if s.sec > max {
			max = s.sec
			best = s.key
		}
	}
	if max <= 0 {
		return ""
	}

	return timeutil.PrayerWindowLabel(best)
}

// weeklyActivity menyusun bar Senin–Minggu dari Senin yang dipilih. Hari tanpa
// sesi grup = 0 menit. IsToday tetap dihitung apa adanya, jadi hanya bar hari
// ini yang menyala saat pekan berjalan yang dipilih.
func weeklyActivity(monday, today time.Time, secondsByDate map[string]int) grouventity.WeeklyActivityGroup {
	sunday := monday.AddDate(0, 0, 6)
	weekRange := formatWeekRange(monday, sunday)

	bars := make([]grouventity.WeeklyBarGroup, 7)
	total := 0
	for i := range 7 {
		d := monday.AddDate(0, 0, i)
		sec := secondsByDate[dateString(d)]
		total += sec
		bars[i] = grouventity.WeeklyBarGroup{
			Day:      indonesianDaysShort[i],
			Date:     dateString(d),
			Duration: grouventity.NewDuration(sec),
			IsToday:  dateString(d) == dateString(today),
		}
	}

	return grouventity.WeeklyActivityGroup{
		WeekRange:     weekRange,
		TotalDuration: grouventity.NewDuration(total),
		Bars:          bars,
	}
}

// formatWeekRange membentuk "1 - 7 Sep 2026" atau "29 Sep - 5 Okt 2026".
func formatWeekRange(monday, sunday time.Time) string {
	if monday.Month() == sunday.Month() {
		return formatDayMonth(monday) + " - " + formatDayMonth(sunday)
	}
	return formatDayMonth(monday) + " - " + formatDayMonth(sunday)
}

func formatDayMonth(d time.Time) string {
	return formatInt(d.Day()) + " " + shortMonth(d.Month()) + " " + formatInt(d.Year())
}

func shortMonth(m time.Month) string {
	months := []string{"", "Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
	return months[int(m)]
}

func formatInt(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// calendarActivity merakit consistency calendar bulanan grup (kolektif).
// Rentang bulan: parameter handler (1–12, tahun berapa pun); nilai di luar itu
// jatuh ke bulan berjalan di zona host. Hari dengan sesi grup = completed; hari
// lampau tanpa sesi = missed; masa depan = upcoming; hari ini = today.
func (s *Service) calendarActivity(ctx context.Context, groupID string, loc *time.Location, today time.Time, month, year int) (grouventity.GroupCalendar, error) {
	todayY, todayM, _ := today.In(loc).Date()
	if month < 1 || month > 12 || year <= 0 {
		month, year = int(todayM), todayY
	}

	monthStart := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
	monthEnd := monthStart.AddDate(0, 1, 0) // eksklusif: awal bulan berikutnya
	daysInMonth := monthStart.AddDate(0, 1, -1).Day()

	// Ambil hanya sesi dalam bulan tsb — bukan seluruh sesi grup. Rentang query
	// diperlebar ±1 hari (UTC) untuk menutup batas zona host (sesi di tepi bulan
	// lokal bisa jatuh sehari sebelum/sesudah batas UTC), lalu disaring presisi
	// terhadap (year, month) zona host di sini.
	queryFrom := monthStart.AddDate(0, 0, -1)
	queryTo := monthEnd.AddDate(0, 0, 1)
	sessions, err := s.sessions.FindByGroupRange(ctx, groupID, queryFrom, queryTo)
	if err != nil {
		return grouventity.GroupCalendar{}, err
	}

	secondsByDate := make(map[string]int, len(sessions))
	for _, sess := range sessions {
		startedAt := sess.StartedAt
		if startedAt.IsZero() {
			startedAt = sess.CreatedAt
		}
		d := startedAt.In(loc)
		if d.Year() == year && int(d.Month()) == month {
			// Kunci map HARUS tanggal lokal `d`, bukan startedAt (UTC): sesi dini
			// hari lokal bisa ber-UTC hari sebelumnya (bahkan bulan sebelumnya),
			// sehingga kalah disaring di atas tapi dibuang dari grid di sini.
			secondsByDate[dateString(d)] += sess.DurationSeconds
		}
	}

	calendar := make([]grouventity.GroupCalendarDay, daysInMonth)
	totalSeconds := 0
	activeDays := 0
	for d := 1; d <= daysInMonth; d++ {
		cur := time.Date(year, time.Month(month), d, 0, 0, 0, 0, time.UTC)
		dateStr := dateString(cur)
		sec := secondsByDate[dateStr]
		totalSeconds += sec
		if sec > 0 {
			activeDays++
		}

		var status string
		switch {
		case sec > 0:
			status = "completed"
		case dateStr == dateString(today):
			status = "today"
		case cur.After(today):
			status = "upcoming"
		default:
			status = "missed"
		}

		calendar[d-1] = grouventity.GroupCalendarDay{
			Date:      dateStr,
			DayNumber: d,
			Status:    status,
			Duration:  grouventity.NewDuration(sec),
		}
	}

	return grouventity.GroupCalendar{
		Month:         month,
		Year:          year,
		MonthLabel:    indonesianFullMonths[month] + " " + formatInt(year),
		TotalDuration: grouventity.NewDuration(totalSeconds),
		ActiveDays:    activeDays,
		Calendar:      calendar,
	}, nil
}

// MemberRelayAnalytics merakit rincian porsi satu anggota untuk endpoint
// GET /groups/{id}/analytics/relay/{userId} (§6.14). Pemanggil harus anggota
// grup; gerbang consent sama dengan analytics lama: anggota tanpa consent
// membawa readings kosong + angka 0, kecuali pemanggil host atau anggota itu
// sendiri. Grup sudah selesai/arsip tetap boleh dibaca (kontribusi historis).
func (s *Service) MemberRelayAnalytics(ctx context.Context, groupID, viewerID, memberID string) (grouventity.MemberRelayAnalytics, error) {
	record, err := s.memberGroup(ctx, groupID, viewerID)
	if err != nil {
		return grouventity.MemberRelayAnalytics{}, err
	}

	loc := loadTimezone(record.HostTimezone)
	s.settleRelayDeadlines(ctx, record, loc)

	membersRows, err := s.members.ListActive(ctx, groupID)
	if err != nil {
		return grouventity.MemberRelayAnalytics{}, err
	}
	membersRows = activeMembers(membersRows)

	// Anggota yang diminta harus anggota aktif grup — kalau tidak, tidak ada
	// yang bisa dirakit (klien mengirim id dari kartu analitik, jadi selalu
	// aktif; jaga tetap tegas).
	var target *repository.MemberRow
	for i := range membersRows {
		if membersRows[i].UserID == memberID {
			target = &membersRows[i]
			break
		}
	}
	if target == nil {
		return grouventity.MemberRelayAnalytics{}, apperror.ErrGroupNotMember
	}

	// Ambil porsi milik SATU anggota ini langsung by assignee — bukan seluruh
	// papan grup lalu difilter di memori. Query terbatas ke (group_id, assignee_id).
	held, err := s.relaySlots.ListReadingsByAssignees(ctx, groupID, []string{memberID})
	if err != nil {
		return grouventity.MemberRelayAnalytics{}, err
	}

	done := 0
	versesRead := 0
	readings := make([]grouventity.MemberReading, 0, len(held))
	for _, rec := range held {
		if rec.Status == grouventity.RelaySlotDone {
			done++
		}
		if v := verseCount(rec); v != nil {
			versesRead += *v
		}
		readings = append(readings, buildReading(rec))
	}

	v := viewer{ID: viewerID, IsHost: groupIsHost(membersRows, viewerID), RevealAll: record.Status != "" && record.Status != grouventity.GroupStatusActive}

	member := buildMember(*target, v, nil)
	readingsOut := readings
	doneOut := done
	takenOut := len(held)
	versesOut := versesRead
	if v.canSeeProgress(memberID, target.ProgressVisible) {
		member = buildMemberWithProgress(*target, v, held)
	} else {
		// Tanpa consent (bukan host, bukan diri sendiri): jangan bocorkan
		// bacaan atau angka apa pun — gerbang yang sama dengan analytics.
		readingsOut = []grouventity.MemberReading{}
		doneOut = 0
		takenOut = 0
		versesOut = 0
	}

	return grouventity.MemberRelayAnalytics{
		Member:        member,
		Readings:      readingsOut,
		PortionsDone:  doneOut,
		PortionsTaken: takenOut,
		VersesRead:    versesOut,
	}, nil
}

// selectedWeekMonday resolves the Monday of the week the reader asked for.
//
// The default is last week, not the current one: the current week only ever has
// one or two days behind it. A requested week is clamped to the life of the
// group, and never later than the smaller of today's week and the target's
// week, so the card cannot navigate into a future the group never reached.
func selectedWeekMonday(today, startDate, targetDate, requested time.Time) time.Time {
	monday, _ := timeutil.LastWeekRange(today)
	if !requested.IsZero() {
		monday, _ = timeutil.WeekRangeFor(requested)
	}

	upper, _ := timeutil.WeekRangeFor(today)
	if !targetDate.IsZero() {
		if targetMonday, _ := timeutil.WeekRangeFor(targetDate); targetMonday.Before(upper) {
			upper = targetMonday
		}
	}

	var lower time.Time
	if !startDate.IsZero() {
		lower, _ = timeutil.WeekRangeFor(startDate)
		// Data lama bisa punya start setelah target. Jaga batas bawah tidak
		// melewati batas atas sebelum menjepit pekan yang diminta.
		if lower.After(upper) {
			lower = upper
		}
	}

	if !lower.IsZero() && monday.Before(lower) {
		monday = lower
	}
	if monday.After(upper) {
		monday = upper
	}

	return monday
}
