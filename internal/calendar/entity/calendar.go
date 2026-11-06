package entity

import (
	"context"
	"fmt"
	"time"

	quranpkg "qurafy-services/pkg/quran"
	"qurafy-services/pkg/timeutil"
)

type Position = quranpkg.Position

// Duration adalah alias tipe durasi bersama (pkg/timeutil.Duration) agar
// kalender, analytics, dan grup melaporkan angka yang sama untuk sesi yang
// sama. Satu definisi untuk seluruh API — jangan menambah salinan di sini.
type Duration = timeutil.Duration

// NewDuration adalah konstruktor bersama; aturan pembulatan hidup di
// timeutil.NewDuration (dari total detik, tanpa minimum 1 menit).
var NewDuration = timeutil.NewDuration

type JuzLabel struct {
	Label string `json:"label"`
	Juz   int    `json:"juz"`
}

type Member struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Image string `json:"image"`
}

type DeepLink struct {
	Kind       string `json:"kind"`
	ScheduleID string `json:"scheduleId,omitempty"`
	GroupID    string `json:"groupId,omitempty"`
	SlotID     string `json:"slotId,omitempty"`
}

type DaySchedule struct {
	ID               string   `json:"id"`
	System           string   `json:"system"`
	SourceID         string   `json:"sourceId"`
	SourceName       string   `json:"sourceName"`
	Title            string   `json:"title"`
	Subtitle         string   `json:"subtitle"`
	Status           string   `json:"status"`
	DayNumber        int      `json:"dayNumber"`
	StartTime        *string  `json:"startTime"`
	EndTime          *string  `json:"endTime"`
	PrayerWindow     *string  `json:"prayerWindow"`
	StartedAt        *string  `json:"startedAt"`
	EndedAt          *string  `json:"endedAt"`
	CompletedAt      *string  `json:"completedAt"`
	Start            Position `json:"start"`
	End              Position `json:"end"`
	VerseCount       int      `json:"verseCount"`
	EstimatedReading string   `json:"estimatedReading"`
	// ReadingDuration adalah menit baca AKTUAL item ini (endedAt - startedAt),
	// bukan estimasi. Bernilai nol untuk item yang belum dibaca, dan untuk
	// porsi grup (sesi baca grup tidak per-porsi).
	ReadingDuration Duration  `json:"readingDuration"`
	Juz             *JuzLabel `json:"juz"`
	IsMine          bool      `json:"isMine"`
	IsOpenForRelay  bool      `json:"isOpenForRelay"`
	IsOverdue       bool      `json:"isOverdue"`
	Member          *Member   `json:"member"`
	ResumeFrom      *Position `json:"resumeFrom"`
	DeepLink        DeepLink  `json:"deepLink"`

	// SortKey dipakai internal untuk sorting deterministik, tidak di-serialize.
	sortStartTime *string
	sortStartedAt *string
}

func (d DaySchedule) SortStartTime() *string { return d.sortStartTime }
func (d DaySchedule) SortStartedAt() *string { return d.sortStartedAt }

func NewDaySchedule() DaySchedule {
	return DaySchedule{}
}

type Counts struct {
	Total     int `json:"total"`
	Completed int `json:"completed"`
	Remaining int `json:"remaining"`
	Missed    int `json:"missed"`
}

type DayTotals struct {
	Seconds     int     `json:"seconds"`
	Minutes     int     `json:"minutes"`
	Hours       float64 `json:"hours"`
	PagesRead   int     `json:"pagesRead"`
	IsTargetMet bool    `json:"isTargetMet"`
}

func NewDayTotals(seconds, pages int, isTargetMet bool) DayTotals {
	d := NewDuration(seconds)
	return DayTotals{
		Seconds:     d.Seconds,
		Minutes:     d.Minutes,
		Hours:       d.Hours,
		PagesRead:   pages,
		IsTargetMet: isTargetMet,
	}
}

type PlanInfo struct {
	System            string `json:"system"`
	SourceID          string `json:"sourceId"`
	SourceName        string `json:"sourceName"`
	Status            string `json:"status"`
	HasSchedulesToday bool   `json:"hasSchedulesToday"`
}

type GroupInfo struct {
	GroupID          string `json:"groupId"`
	MemberCount      int    `json:"memberCount"`
	DailyTargetPages int    `json:"dailyTargetPages"`
}

type DayResponse struct {
	Date      string        `json:"date"`
	WeekStart string        `json:"weekStart"`
	Timezone  string        `json:"timezone"`
	Schedules []DaySchedule `json:"schedules"`
	Habits    []HabitItem   `json:"habits"`
	Counts    Counts        `json:"counts"`
	GroupInfo *GroupInfo    `json:"groupInfo"`
	Plans     []PlanInfo    `json:"plans"`
	Totals    DayTotals     `json:"totals"`
}

type MonthDay struct {
	Date      string          `json:"date"`
	IsToday   bool            `json:"isToday"`
	Schedules []MonthSchedule `json:"schedules"`
	Habits    []HabitItem     `json:"habits"`
	Totals    DayTotals       `json:"totals"`
}

// HabitItem is one habit's completion/increment row on a single date. Every
// active manual habit appears from its creation date onward; a habit with no
// entry shows value 0. Past dates that did not meet the target are "missed".
// Unlike a schedule it carries no Quran position.
type HabitItem struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	IconKey string `json:"iconKey"`
	Mode    string `json:"mode"` // "done" | "increment"
	Value   int    `json:"value"`
	Target  *int   `json:"target"` // null for "done" mode
	Status  string `json:"status"` // "done" | "inProgress" | "pending"
}

type MonthSchedule struct {
	System     string    `json:"system"`
	SourceID   string    `json:"sourceId"`
	SourceName string    `json:"sourceName"`
	Status     string    `json:"status"`
	DayNumber  int       `json:"dayNumber"`
	Juz        *JuzLabel `json:"juz"`
}

type MonthResponse struct {
	From     string     `json:"from"`
	To       string     `json:"to"`
	Timezone string     `json:"timezone"`
	Days     []MonthDay `json:"days"`
}

type WeekDay struct {
	Date       string    `json:"date"`
	DayName    string    `json:"dayName"`
	IsToday    bool      `json:"isToday"`
	HasContent bool      `json:"hasContent"`
	Systems    []string  `json:"systems"`
	Juz        *JuzLabel `json:"juz"`
}

type WeekResponse struct {
	WeekStart string    `json:"weekStart"`
	WeekEnd   string    `json:"weekEnd"`
	Timezone  string    `json:"timezone"`
	Days      []WeekDay `json:"days"`
}

// --- Data source types (query results) ---

type ActivePlan struct {
	ID          string
	UserID      string
	Name        string
	StartDate   time.Time
	TargetDate  time.Time
	PausedUntil *time.Time
}

type PersonalSchedule struct {
	ID             string
	PlanID         string
	DayNumber      int
	ScheduledDate  time.Time
	StartPosition  Position
	EndPosition    Position
	Status         *string
	FirstStartedAt *time.Time
	LastEndedAt    *time.Time
	// TotalDurationSeconds adalah jumlah duration_seconds seluruh sesi baca
	// untuk jadwal ini — angka nyata, bukan selisih timestamp.
	TotalDurationSeconds int
}

type GroupSlot struct {
	ID            string
	GroupID       string
	AssigneeID    *string
	DayNumber     int
	ScheduledDate time.Time
	SlotStart     *string
	SlotEnd       *string
	StartSurah    int
	StartAyah     int
	EndSurah      int
	EndAyah       int
	Status        string
	OpenForRelay  bool
	CompletedAt   *time.Time
}

type PauseRange struct {
	StartDate time.Time
	EndDate   time.Time
}

// ShouldEmit menegakkan BR-CAL-6: porsi grup hanya dipancarkan bila milik
// pembaca atau terbuka untuk relay. Porsi anggota lain yang tertutup tidak
// pernah muncul — kalender tidak membocorkan papan giliran.
func (s GroupSlot) ShouldEmit(userID string) bool {
	if s.AssigneeID != nil && *s.AssigneeID == userID {
		return true
	}
	return s.OpenForRelay
}

// JuzLabelFor menegakkan BR-CAL-7: strip juz menandai ayat itu berada di juz
// berapa — bukan hanya saat slot kebetulan dimulai tepat di ayat pertama juz.
// Slot yang mulai di tengah juz tetap mendapat strip, karena pembaca justru
// perlu tahu posisinya di juz mana.
func JuzLabelFor(surah, ayah int) *JuzLabel {
	juz, err := quranpkg.JuzForVerse(surah, ayah)
	if err != nil {
		return nil
	}
	return &JuzLabel{Label: fmt.Sprintf("Juz %d", juz), Juz: juz}
}

// PersonalDayStatus menegakkan BR-CAL-3 dan BR-CAL-5. Status tersimpan dipakai
// apa adanya; selebihnya diturunkan dari tanggal agar kalender tidak menunggu
// scheduler. Jeda menimpa missed.
func PersonalDayStatus(storedStatus *string, date, today time.Time, paused bool) string {
	if paused {
		return "paused"
	}

	if storedStatus != nil {
		return *storedStatus
	}

	switch {
	case date.Before(today):
		return "missed"
	case date.Equal(today):
		return "today"
	default:
		return "upcoming"
	}
}

// GroupDayStatus menegakkan BR-CAL-4: status grup mencerminkan keadaan
// porsinya, bukan hanya tanggalnya.
func GroupDayStatus(isStarted bool, slots []GroupSlot, date, today time.Time) string {
	if !isStarted {
		return "paused"
	}

	if len(slots) == 0 {
		switch {
		case date.Before(today):
			return "missed"
		case date.Equal(today):
			return "today"
		default:
			return "upcoming"
		}
	}

	allDone := true
	anyDone := false
	for _, s := range slots {
		if s.Status == "done" {
			anyDone = true
		} else {
			allDone = false
		}
	}

	if allDone {
		return "completed"
	}

	if date.Before(today) {
		if anyDone {
			return "partial"
		}
		return "missed"
	}

	if date.Equal(today) {
		if anyDone {
			return "partial"
		}
		return "today"
	}

	return "upcoming"
}

type DailyStatRow struct {
	ActivityDate         time.Time
	Scope                string
	TotalDurationSeconds int
	TotalPagesRead       int
	TotalVersesRead      int
	IsTargetMet          bool
}

// HabitEntryRow is one source row: a habit's entry on one local date, with the
// done flag already decided in SQL.
type HabitEntryRow struct {
	HabitID   string
	EntryDate time.Time
	Title     string
	IconKey   string
	Mode      string
	Target    *int
	Value     int
	IsDone    bool
}

type GroupInfoRow struct {
	GroupID      string
	Name         string
	IsStarted    bool
	HostTimezone string
	StartDate    time.Time
	TargetDate   time.Time
	// Target ayat grup (nullable di DB — mode "bersama" belum dipakai).
	// Dipakai menurunkan DailyTargetPages, bukan disimpan sebagai kolom.
	TargetStartSurah *int
	TargetStartAyah  *int
	TargetEndSurah   *int
	TargetEndAyah    *int
	MemberCount      int
	SlotCount        int
}

// DailyTargetPages menurunkan target halaman harian dari rentang ayat grup
// dibagi jumlah porsi. Bila rentang belum diisi (grup belum mulai / target
// kosong) hasilnya 0 — tidak pernah ditebak.
func (g GroupInfoRow) DailyTargetPages() int {
	if g.TargetStartSurah == nil || g.TargetStartAyah == nil ||
		g.TargetEndSurah == nil || g.TargetEndAyah == nil || g.SlotCount <= 0 {
		return 0
	}

	verses := quranpkg.VersesBetween(
		*g.TargetStartSurah, *g.TargetStartAyah,
		*g.TargetEndSurah, *g.TargetEndAyah,
	)
	if verses <= 0 {
		return 0
	}

	// 1 halaman mushaf Madani ≈ 10 ayat. Dibulatkan ke atas supaya porsi yang
	// tetap harus dibaca tidak pernah tampil 0 halaman.
	pages := max((verses+g.SlotCount-1)/g.SlotCount/10, 1)
	return pages
}

// Source adalah port data kalender. Usecase bergantung pada interface ini,
// bukan pada repository konkret.
type Source interface {
	FindActivePlan(ctx context.Context, userID string) (*ActivePlan, error)
	ListPersonalSchedules(ctx context.Context, userID string, from, to time.Time) ([]PersonalSchedule, error)
	ListGroupSlots(ctx context.Context, userID string, from, to time.Time) ([]GroupSlot, error)
	ListPauses(ctx context.Context, userID string, from, to time.Time) ([]PauseRange, error)
	ListDailyStats(ctx context.Context, userID string, from, to time.Time) ([]DailyStatRow, error)
	ListHabitEntries(ctx context.Context, userID string, from, to time.Time, tz string) ([]HabitEntryRow, error)
	ListGroupInfos(ctx context.Context, userID string) ([]GroupInfoRow, error)
}
