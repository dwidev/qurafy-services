package entity

import (
	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

// Group khatam (Khatam Bareng). Bentuk field memetakan 1:1 ke wire shape di
// docs/features/khatam-group.md §6.0. Mode "bersama" ditunda (§11), jadi hanya
// mode estafet yang dipakai runtime.

// GroupMode adalah mode sebuah grup. Terkunci setelah grup dibuat.
type GroupMode string

const (
	GroupModeEstafet GroupMode = "estafet"
	// GroupModeBersama belum didukung runtime (422 GROUP_MODE_UNSUPPORTED).
	GroupModeBersama GroupMode = "bersama"
)

// GroupStatus adalah status siklus hidup grup.
type GroupStatus string

const (
	GroupStatusActive    GroupStatus = "active"
	GroupStatusCompleted GroupStatus = "completed"
	GroupStatusArchived  GroupStatus = "archived"
)

// MembershipStatus adalah status keanggotaan seorang anggota.
type MembershipStatus string

const (
	MembershipActive  MembershipStatus = "active"
	MembershipLeft    MembershipStatus = "left"
	MembershipPending MembershipStatus = "pending"
)

// MemberRole adalah peran anggota dalam grup.
type MemberRole string

const (
	MemberRoleHost   MemberRole = "host"
	MemberRoleMember MemberRole = "member"
)

// DefaultProgressVisible adalah consent awal seorang anggota saat bergabung.
// Bawaan TERLIHAT: kemajuan anggota baru langsung tampil ke anggota lain. Yang
// bisa dilakukan anggota adalah MENYEMBUNYIKAN lewat Setelan Privasi setelah ia
// bergabung (PUT /groups/{groupId}/privacy). Host tetap melihat semuanya
// (BR-GROUP-1 pengecualian host). Lihat docs/features/khatam-group.md §5/§6.10.
const DefaultProgressVisible = true

// RelaySlotStatus adalah status satu porsi estafet.
type RelaySlotStatus string

const (
	RelaySlotScheduled RelaySlotStatus = "scheduled"
	RelaySlotTaken     RelaySlotStatus = "taken"
	RelaySlotDone      RelaySlotStatus = "done"
	RelaySlotMissed    RelaySlotStatus = "missed"
)

// ArchiveStatus adalah label turunan untuk kartu riwayat (GroupArchiveSummary.status).
// Nilainya tidak disimpan sebagai kolom tunggal; lihat docs/features/khatam-group.md §8.
type ArchiveStatus string

const (
	ArchiveStatusActive    ArchiveStatus = "active"
	ArchiveStatusCompleted ArchiveStatus = "completed"
	ArchiveStatusLeft      ArchiveStatus = "left"
	ArchiveStatusArchived  ArchiveStatus = "archived"
)

// VersePosition adalah alias dari tipe posisi bersama (quran.Position).
// Dipakai RelaySlot.start/end dan MemberReading.start/end.
//
// BREAKING (belum rilis): juz/page kini wajib (int, bukan pointer), supaya
// seragam dengan khatam personal, analytics, dan recap.
type VersePosition = quranpkg.Position

// Group adalah grup khatam seperti tampil di wire shape §6.0.1.
//
// Members adalah sumber tunggal daftar anggota. Isinya PENUH di layar yang
// memang butuh roster (/me, Detail, History detail), dan CUPLIKAN (maks
// memberPreviewLimit) di kartu ringkas seperti GroupArchiveSummary (§6.15).
// Tidak ada field previewMembers terpisah lagi — satu field, beda panjang.
type Group struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Mode       GroupMode `json:"mode"`
	StartDate  string    `json:"startDate"`
	TargetDate string    `json:"targetDate"`
	// ReadingRangeStart adalah titik mulai bacaan grup. Seluruh ayat dari sini
	// sampai 114:6 dibagi ke porsi estafet. Default 1:1 (seluruh mushaf).
	ReadingRangeStart         *VersePosition `json:"readingRangeStart"`
	MemberCount               int            `json:"memberCount"`
	CollectiveProgressPercent int            `json:"collectiveProgressPercent"`
	// Status adalah status siklus hidup grup: "active" | "completed" | "archived".
	// IsArchived tetap dikirim untuk kompatibilitas, tetapi status inilah yang
	// membedakan grup selesai dari grup yang masih berjalan.
	Status     GroupStatus `json:"status"`
	IsArchived bool        `json:"isArchived"`
	IsHost     bool        `json:"isHost"`
	IsStarted  bool        `json:"isStarted"`
	// IsStartLocked: true bila grup dijadwalkan mulai otomatis pada startDate
	// (di masa depan) sehingga host TIDAK boleh memulai manual lebih awal. Saat
	// startDate tiba, grup mulai sendiri (lazy) dan flag ini kembali false.
	IsStartLocked bool          `json:"isStartLocked"`
	Members       []GroupMember `json:"members"`
}

// GroupMember adalah satu anggota seperti tampil di wire shape §6.0.2.
// ProgressPercent nullable: dikirim angka bila pemanggil boleh melihatnya
// (anggota itu terlihat ATAU pemanggil host); selain itu null (jangan 0).
//
// MembershipStatus: "active" (anggota penuh) atau "pending" (diundang, belum
// menekan Terima — tampil di roster host tapi belum dapat porsi).
type GroupMember struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	IsHost bool   `json:"isHost"`
	IsMe   bool   `json:"isMe"`
	// Image adalah URL foto profil anggota; null bila pengguna belum punya foto
	// (mis. akun Google tanpa gambar). Klien menampilkan avatar inisial saat null.
	Image            *string          `json:"image"`
	MembershipStatus MembershipStatus `json:"membershipStatus"`
	HasConsent       bool             `json:"hasConsent"`
	ProgressPercent  *int             `json:"progressPercent"`
}

// GroupInvitation adalah satu undangan pending untuk pemanggil (§6.17):
// grup yang mengundangnya, siapa hostnya, dan kapan undangan berakhir.
type GroupInvitation struct {
	GroupID    string `json:"groupId"`
	GroupName  string `json:"groupName"`
	Mode       string `json:"mode"`
	TargetDate string `json:"targetDate"`
	HostID     string `json:"hostId"`
	HostName   string `json:"hostName"`
	InvitedAt  string `json:"invitedAt"`
	ExpiresAt  string `json:"expiresAt"`
}

// RelaySlot adalah satu porsi estafet seperti tampil di wire shape §6.0.3.
type RelaySlot struct {
	ID             string          `json:"id"`
	DayNumber      int             `json:"dayNumber"`
	Date           string          `json:"date"`
	TimeRange      string          `json:"timeRange"`
	VerseRange     string          `json:"verseRange"`
	Start          *VersePosition  `json:"start"`
	End            *VersePosition  `json:"end"`
	VerseCount     *int            `json:"verseCount"`
	Status         RelaySlotStatus `json:"status"`
	IsMe           bool            `json:"isMe"`
	IsOpenForRelay bool            `json:"isOpenForRelay"`
	// Member adalah identitas pemegang porsi (id, nama, foto profil) untuk
	// kartu papan giliran — satu-satunya tempat nama pemegang dibawa. Terisi saat
	// porsi punya pemegang; null saat porsi belum dipegang.
	//
	// Papan giliran TIDAK menegakkan consent privasi progres: identitas pemegang
	// selalu tampil, sehingga `member == null` selalu berarti "Belum dipegang".
	// Gerbang consent tetap berlaku di endpoint lain (detail anggota, analytics,
	// riwayat sesi) yang membawa angka progres, bukan di papan giliran ini.
	//
	// Untuk porsi pemanggil sendiri, Name diisi "Kamu" bila nama tampil kosong.
	Member *RelaySlotMember `json:"member"`
	// IsOverdue: porsi sudah lewat hari gilirannya (scheduled_date < hari ini)
	// dan belum tuntas. Porsi seperti ini tetap memegang pemilik aslinya DAN
	// terbuka untuk diambil anggota lain — jadi ia bisa sekaligus isMe:true
	// (milik pemanggil) dan isOverdue:true. Klien memakainya untuk menandai
	// "Lewat tenggat", bukan menganggapnya giliran normal.
	IsOverdue bool `json:"isOverdue"`
	// ResumeFrom: posisi ayat berikutnya yang harus dibaca pemanggil untuk porsi
	// ini (ujung sesi terjauh + 1). Hanya diisi bila porsi MILIK pemanggil
	// (isMe:true) dan masih berjalan; null untuk porsi orang lain, porsi yang
	// belum pernah dibaca, dan porsi yang sudah done/missed. Tanpa field ini
	// klien tak punya cara tahu harus melanjutkan dari ayat berapa.
	ResumeFrom *VersePosition `json:"resumeFrom"`
	// SessionSummary: ringkasan sesi baca PORSI ini (jumlah sesi, total durasi,
	// posisi terakhir). null bila belum ada sesi.
	//
	// BERBEDA dari ResumeFrom: ini diisi untuk SEMUA porsi, termasuk milik orang
	// lain — sebab ia menggambarkan porsi (unit bacaan bersama dalam estafet),
	// bukan aktivitas pribadi pemanggil. Sesi hanya bisa ditulis pemegang porsi
	// saat itu, jadi isinya tak pernah memuat pihak ketiga; dan tak ada identitas
	// siapa pun di dalamnya, hanya angka agregat.
	SessionSummary *RelaySlotSessionSummary `json:"sessionSummary"`
}

// RelaySlotMember adalah identitas pemegang satu porsi estafet pada papan
// giliran: id anggota, nama tampil, dan foto profil (nullable).
//
// Dipisah dari GroupMember karena papan giliran hanya butuh identitas minimal
// untuk avatar — bukan status keanggotaan, consent, atau progres — sehingga
// identitasnya bisa di-JOIN langsung pada query porsi (satu query per halaman,
// tanpa N+1) alih-alih menarik roster grup penuh.
type RelaySlotMember struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Image adalah URL foto profil pemegang; null bila pengguna belum punya foto
	// (mis. akun Google tanpa gambar). Klien menampilkan avatar inisial saat null.
	Image *string `json:"image"`
}

// RelaySlotSessionSummary adalah ringkasan sesi baca sebuah PORSI (bukan orang),
// meniru sessionSummary khatam individu (internal/khatam/entity) agar klien bisa
// memakai tipe & parser yang sama.
//
// Dihitung dari SELURUH sesi porsi itu — termasuk sesi pemegang sebelumnya bila
// porsi sudah di-relay ke orang lain. Inilah yang benar untuk estafet: porsi
// adalah satu unit bacaan yang diselesaikan bersama, bukan milik satu orang
// selamanya.
type RelaySlotSessionSummary struct {
	SessionCount     int            `json:"sessionCount"`
	TotalDuration    Duration       `json:"totalDuration"`
	LastReadPosition *VersePosition `json:"lastReadPosition"`
	// ResumePosition: ayat SETELAH ujung sesi TERJAUH porsi ini — rumus yang
	// sama persis dengan RelaySlot.ResumeFrom dan sessionSummary khatam
	// personal, sehingga klien boleh memakai satu model SessionSummary untuk
	// keduanya.
	//
	// null bila: porsi BUKAN milik pemanggil (isMe:false), porsi sudah done,
	// belum ada sesi yang berakhir, atau bacaan sudah sampai ayat terakhir
	// Al-Qur'an.
	//
	// Perhatikan bedanya dengan LastReadPosition: yang itu End sesi
	// TERAKHIR (posisi terakhir yang disentuh), sedangkan ini ujung TERJAUH
	// + 1 (posisi lanjut baca). Dua field ini sengaja berbeda maksud.
	//
	// Berbeda dari LastReadPosition yang terisi untuk SEMUA porsi, field ini
	// lebih ketat: posisi lanjut bacaan anggota lain tak boleh bocor
	// (BR-GROUP-1), sama seperti ResumeFrom di level porsi.
	ResumePosition *VersePosition `json:"resumePosition"`
}

// RelaySlotsSummary adalah angka ringkas SELURUH papan giliran satu grup,
// dihitung lewat agregat DB (bukan dari satu halaman yang sedang dibuka).
// Dipakai header papan giliran ("X bagian · Y selesai") supaya angkanya benar
// walau klien hanya memegang satu halaman. Sengaja TIDAK mengikuti filter papan
// (status/date/mine) — selalu mencerminkan seluruh grup.
type RelaySlotsSummary struct {
	TotalSlots int `json:"totalSlots"`
	DoneSlots  int `json:"doneSlots"`
	OpenSlots  int `json:"openSlots"`
}

// GroupDetail adalah payload gabungan untuk layar Detail (§6.0.8 / §6.3):
// satu panggilan cukup untuk seluruh layar. Roster anggota ada di Group.Members
// (penuh) — tidak ada field Members terpisah di level ini.
//
// Bagian terbuka sengaja TIDAK diikutkan sebagai daftar: klien memuatnya
// langsung dari endpoint relay-slots berpaginasi (?status=open). Yang tersisa di
// sini hanya OpenRelayCount sebagai angka badge, supaya klien tahu ada berapa
// porsi terbuka tanpa panggilan tambahan.
type GroupDetail struct {
	Group          Group       `json:"group"`
	RelaySlots     []RelaySlot `json:"relaySlots"`
	OpenRelayCount int         `json:"openRelayCount"`
	// CanRegenerateRelay: boleh-tidaknya tombol "Susun ulang" (regenerate relay,
	// §6.6b) ditampilkan. true hanya bila pemanggil HOST, grup sudah berjalan,
	// DAN ada porsi terbuka di tanggal > hari ini — cermin hasOpenFutureSlot,
	// jadi true berarti aksi benar-benar menyusun ulang (bukan no-op).
	CanRegenerateRelay bool `json:"canRegenerateRelay"`
	// MySlots: giliran pemanggil yang BELUM tuntas dengan tanggal <= hari ini
	// (termasuk porsi pinjaman yang lewat tenggat), urut tanggal menaik — porsi
	// paling terlambat lebih dulu, supaya pemanggil menyelamatkannya. Selalu
	// array; `[]` bila pemanggil tak punya porsi semacam itu (termasuk saat lobby).
	//
	// Porsi MENDATANG (tanggal > hari ini) TIDAK ikut di sini — papan giliran
	// berikutnya ada di relaySlots.
	MySlots []RelaySlot `json:"mySlots"`
}

// GroupLobby adalah payload ruang tunggu (isStarted:false): hanya roster anggota,
// tanpa porsi. Bentuknya = GroupDetail dengan relaySlots kosong.

// GroupInvite adalah info undangan (§6.7).
type GroupInvite struct {
	Code       string  `json:"code"`
	InviteLink string  `json:"inviteLink"`
	IsClosed   bool    `json:"isClosed"`
	ClosedAt   *string `json:"closedAt"`
	ValidUntil string  `json:"validUntil"`
	// IsActive: undangan saat ini benar-benar bisa dipakai join. Sudah
	// memperhitungkan isClosed, window join 7 hari, DAN status grup
	// (completed/archived menolak anggota baru). Mobile cukup membaca boolean ini
	// untuk menyalakan/mematikan tombol share — jangan menghitung ulang tanggalnya.
	IsActive bool `json:"isActive"`
}

// GroupArchiveSummary adalah kartu riwayat (§6.15).
type GroupArchiveSummary struct {
	Group         Group         `json:"group"`
	Status        ArchiveStatus `json:"status"`
	PortionsDone  int           `json:"portionsDone"`
	PortionsTotal int           `json:"portionsTotal"`
	MemberCount   int           `json:"memberCount"`
}

// GroupHistoryDetail adalah payload layar Detail riwayat (§6.16). Roster penuh
// ada di Group.Members — tidak ada field Members terpisah di level ini.
type GroupHistoryDetail struct {
	Group   Group               `json:"group"`
	Summary GroupArchiveSummary `json:"summary"`
}

// SlotBreakdown adalah sebaran status porsi pada analitik (§6.0.4.1).
type SlotBreakdown struct {
	Done      int `json:"done"`
	Taken     int `json:"taken"`
	Scheduled int `json:"scheduled"`
	Missed    int `json:"missed"`
	Open      int `json:"open"`
}

// ProgressPoint adalah satu titik seri progres kolektif (§6.0.4.2).
type ProgressPoint struct {
	Date    string `json:"date"`
	Percent int    `json:"percent"`
}

// MemberContribution adalah kontribusi satu anggota — tanpa urutan berarti.
type MemberContribution struct {
	Member        GroupMember `json:"member"`
	PortionsDone  int         `json:"portionsDone"`
	PortionsTaken int         `json:"portionsTaken"`
}

// MemberReading adalah satu bacaan "siapa membaca apa" (§6.0.4.3).
type MemberReading struct {
	ID         string          `json:"id"`
	VerseRange string          `json:"verseRange"`
	Start      *VersePosition  `json:"start"`
	End        *VersePosition  `json:"end"`
	VerseCount *int            `json:"verseCount"`
	Status     RelaySlotStatus `json:"status"`
	Date       string          `json:"date"`
	TimeRange  string          `json:"timeRange"`
}

// MemberDetail adalah ringkasan satu anggota untuk kartu analitik (§6.0.4.3).
// Sengaja TANPA daftar bacaan: rincian porsi per anggota memakan payload dan
// berat di sisi klien, jadi ia dipindah ke endpoint khusus
// GET /groups/{id}/analytics/relay/{userId} yang di-hit saat kartu anggota
// di-tap (lihat MemberRelayAnalytics).
type MemberDetail struct {
	Member        GroupMember `json:"member"`
	PortionsDone  int         `json:"portionsDone"`
	PortionsTaken int         `json:"portionsTaken"`
	VersesRead    int         `json:"versesRead"`
}

// Duration adalah alias tipe durasi bersama (pkg/timeutil.Duration): seconds,
// minutes, hours dalam satu objek. Satu definisi untuk seluruh API — jangan
// menambah salinan di package ini.
type Duration = timeutil.Duration

// NewDuration adalah konstruktor bersama; aturan pembulatan hidup di
// timeutil.NewDuration (dari total detik, tanpa minimum 1 menit).
var NewDuration = timeutil.NewDuration

// PrayerDistribution adalah sebaran durasi baca kolektif grup per interval
// sholat (detik). Key mengikuti timeutil.PrayerWindowKey: subuh, dhuha, dzuhur,
// ashar, maghrib, isya, night. PrimeTimeWindow adalah label interval dengan
// durasi terbesar ("Ba'da Subuh", dsb) — kosong bila belum ada sesi.
type PrayerDistribution struct {
	Subuh           int    `json:"subuh"`
	Dhuha           int    `json:"dhuha"`
	Dzuhur          int    `json:"dzuhur"`
	Ashar           int    `json:"ashar"`
	Maghrib         int    `json:"maghrib"`
	Isya            int    `json:"isya"`
	Night           int    `json:"night"`
	PrimeTimeWindow string `json:"primeTimeWindow"`
	// Total: durasi kolektif dalam tiga satuan sekaligus. Detik adalah sumber
	// kebenaran; menit & jam memakai aturan yang sama dengan bar mingguan.
	Total Duration `json:"total"`
}

// WeeklyBarGroup adalah satu batang aktivitas minguan grup: total durasi baca
// kolektif pada hari itu (agregat seluruh anggota).
type WeeklyBarGroup struct {
	Day      string   `json:"day"`
	Date     string   `json:"date"`
	Duration Duration `json:"duration"`
	IsToday  bool     `json:"isToday"`
}

// WeeklyActivityGroup adalah aktivitas mingguan grup: durasi per hari pada
// pekan (Senin–Minggu) yang memuat hari ini di zona host.
type WeeklyActivityGroup struct {
	WeekRange     string           `json:"weekRange"`
	TotalDuration Duration         `json:"totalDuration"`
	Bars          []WeeklyBarGroup `json:"bars"`
}

// GroupCalendarDay adalah satu hari consistency calendar grup.
type GroupCalendarDay struct {
	Date      string   `json:"date"`
	DayNumber int      `json:"dayNumber"`
	Status    string   `json:"status"` // completed | today | missed | upcoming
	Duration  Duration `json:"duration"`
}

// GroupCalendar adalah consistency calendar bulanan grup (§6.0.4). Rentangnya
// dipilih lewat query ?month=&year=; tanpa parameter berarti bulan berjalan di
// zona host.
type GroupCalendar struct {
	Month         int                `json:"month"`
	Year          int                `json:"year"`
	MonthLabel    string             `json:"monthLabel"`
	TotalDuration Duration           `json:"totalDuration"`
	ActiveDays    int                `json:"activeDays"`
	Calendar      []GroupCalendarDay `json:"calendar"`
}

// GroupAnalytics adalah payload layar Analitik grup (§6.0.4).
type GroupAnalytics struct {
	Progress              []ProgressPoint      `json:"progress"`
	Slots                 SlotBreakdown        `json:"slots"`
	Contributions         []MemberContribution `json:"contributions"`
	MemberDetails         []MemberDetail       `json:"memberDetails"`
	PrayerDistribution    PrayerDistribution   `json:"prayerDistribution"`
	WeeklyActivity        WeeklyActivityGroup  `json:"weeklyActivity"`
	Calendar              GroupCalendar        `json:"calendar"`
	CurrentStreak         int                  `json:"currentStreak"`
	LongestStreak         int                  `json:"longestStreak"`
	AveragePortionsPerDay float64              `json:"averagePortionsPerDay"`
	RangeStart            string               `json:"rangeStart"`
	RangeEnd              string               `json:"rangeEnd"`
}

// MemberRelayAnalytics adalah respons GET /groups/{id}/analytics/relay/{userId}:
// rincian porsi (relay slots) satu anggota, di-hit saat kartu anggota di-tap.
// Anggota tanpa consent (dan pemanggil bukan host/dirinya sendiri) membawa
// readings kosong + angka 0 — gerbang consent yang sama dengan analytics lama.
type MemberRelayAnalytics struct {
	Member        GroupMember     `json:"member"`
	Readings      []MemberReading `json:"readings"`
	PortionsDone  int             `json:"portionsDone"`
	PortionsTaken int             `json:"portionsTaken"`
	VersesRead    int             `json:"versesRead"`
}

// UserSearchResult adalah satu hasil pencarian pengguna untuk undang manual (§6.13).
type UserSearchResult struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Image adalah URL foto profil kandidat; null bila tak ada, sehingga klien
	// menampilkan avatar inisial.
	Image *string `json:"image"`
}

// GroupSession adalah satu sesi baca anggota grup (BR-GROUP-11/12). Ditulis
// lewat POST /groups/{id}/sessions; menutup seluruh ayat porsi → porsi 'done'.
type GroupSession struct {
	ID        string         `json:"id"`
	GroupID   string         `json:"groupId"`
	SlotID    string         `json:"slotId"`
	UserID    string         `json:"userId"`
	Start     *VersePosition `json:"start"`
	End       *VersePosition `json:"end"`
	StartedAt string         `json:"startedAt"`
	EndedAt   *string        `json:"endedAt"`
	Duration  Duration       `json:"duration"`
	CreatedAt string         `json:"createdAt"`
}

// CreateGroupSessionResult adalah hasil POST sesi baca grup: sesi yang dibuat
// + keadaan porsi setelahnya, supaya klien tak perlu memuat ulang papan.
type CreateGroupSessionResult struct {
	Session            GroupSession `json:"session"`
	Slot               RelaySlot    `json:"slot"`
	CollectiveProgress int          `json:"collectiveProgressPercent"`
	// MyProgressPercent adalah progres PRIBADI pemanggil (porsi done ÷ total
	// porsi yang pernah/ sedang dipegangnya), supaya mobile bisa memperbarui
	// angka progres dirinya sendiri secara reaktif tanpa memuat ulang Detail.
	// Rumus & nullability-nya identik dengan `progressPercent` roster
	// (BR-GROUP-1): nil bila pemanggil belum pernah memegang porsi, bukan 0.
	MyProgressPercent *int `json:"myProgressPercent"`
}

// RelaySlotSessionHistory meniru ScheduleSessionHistory khatam personal
// (internal/khatam/entity): riwayat sesi SATU porsi, dikunci relay slot id
// (analog schedule id). Dipakai GET /groups/{groupId}/relay-slots/{slotId}/sessions.
type RelaySlotSessionHistory struct {
	SlotID         string                   `json:"slotId"`
	TotalSessions  int                      `json:"totalSessions"`
	TotalDuration  Duration                 `json:"totalDuration"`
	SessionSummary *RelaySlotSessionSummary `json:"sessionSummary"`
	Sessions       []RelaySlotSessionItem   `json:"sessions"`
}

// RelaySlotSessionItem meniru SessionHistoryItem khatam personal.
type RelaySlotSessionItem struct {
	ID            string         `json:"id"`
	SessionNumber int            `json:"sessionNumber"`
	StartPosition VersePosition  `json:"startPosition"`
	EndPosition   *VersePosition `json:"endPosition,omitempty"`
	StartedAt     string         `json:"startedAt"`
	EndedAt       *string        `json:"endedAt,omitempty"`
	Duration      Duration       `json:"duration"`
}

// RelaySlotShareSummary adalah payload aman untuk share card satu porsi estafet:
// konteks grup + porsi plus ringkasan sesinya. Tidak memuat refleksi, catatan
// pribadi, daftar sesi mentah, atau identitas pemegang porsi.
type RelaySlotShareSummary struct {
	GroupID        string                   `json:"groupId"`
	GroupName      string                   `json:"groupName"`
	SlotID         string                   `json:"slotId"`
	DayNumber      int                      `json:"dayNumber"`
	Date           string                   `json:"date"`
	TimeRange      string                   `json:"timeRange"`
	VerseRange     string                   `json:"verseRange"`
	Start          *VersePosition           `json:"start"`
	End            *VersePosition           `json:"end"`
	VerseCount     *int                     `json:"verseCount"`
	Status         RelaySlotStatus          `json:"status"`
	SessionSummary *RelaySlotSessionSummary `json:"sessionSummary"`
}
