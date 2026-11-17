package entity

import "time"

type Category string

const (
	CategoryPrayer       Category = "prayer"
	CategoryWorship      Category = "worship"
	CategoryQuran        Category = "quran"
	CategorySelfCare     Category = "selfCare"
	CategoryLearning     Category = "learning"
	CategoryOther        Category = "other"
	CategoryExercise     Category = "exercise"
	CategoryHealth       Category = "health"
	CategorySleep        Category = "sleep"
	CategoryFamily       Category = "family"
	CategoryWork         Category = "work"
	CategorySocial       Category = "social"
	CategoryMorning      Category = "morning"
	CategoryNight        Category = "night"
	CategoryFood         Category = "food"
	CategoryFinance      Category = "finance"
	CategoryHobby        Category = "hobby"
	CategoryHousehold    Category = "household"
	CategoryCreativity   Category = "creativity"
	CategoryWriting      Category = "writing"
	CategoryMusic        Category = "music"
	CategoryHygiene      Category = "hygiene"
	CategoryReflection   Category = "reflection"
	CategoryProductivity Category = "productivity"
	CategoryCooking      Category = "cooking"
	CategoryLanguage     Category = "language"
)

func (c Category) IsValid() bool {
	switch c {
	case CategoryPrayer, CategoryWorship, CategoryQuran, CategorySelfCare, CategoryLearning, CategoryOther,
		CategoryExercise, CategoryHealth, CategorySleep, CategoryFamily, CategoryWork, CategorySocial,
		CategoryMorning, CategoryNight, CategoryFood, CategoryFinance,
		CategoryHobby, CategoryHousehold, CategoryCreativity, CategoryWriting, CategoryMusic, CategoryHygiene,
		CategoryReflection, CategoryProductivity, CategoryCooking, CategoryLanguage:
		return true
	default:
		return false
	}
}

type Mode string

const (
	ModeDone      Mode = "done"
	ModeIncrement Mode = "increment"
)

func (m Mode) IsValid() bool {
	return m == ModeDone || m == ModeIncrement
}

type Source string

const (
	SourceManual         Source = "manual"
	SourceDerivedTilawah Source = "derived_tilawah"
)

type Status string

const (
	StatusActive   Status = "active"
	StatusArchived Status = "archived"
	// StatusUpcoming is derived on read when an active habit starts in the
	// future. It is never stored or accepted as input.
	StatusUpcoming Status = "upcoming"
)

func (s Status) IsValid() bool {
	return s == StatusActive || s == StatusArchived
}

// Habit is the stored form of a user-created habit. Prayer (sholat fardhu) is a
// fixed catalogue outside this table; see prayer.go.
type Habit struct {
	ID     string
	UserID string
	// RequestID is the client-supplied create idempotency key, empty for rows
	// created without one. It is never sent on the wire.
	RequestID     string
	Title         string
	IconKey       string
	Category      Category
	Mode          Mode
	ScheduleLabel string
	Target        *int
	TargetUnit    string
	IsPinned      bool
	Source        Source
	Status        Status
	// StartDate is the first local date the habit can be checked, stored at
	// 00:00 UTC like every other date in this domain.
	StartDate       time.Time
	ReminderEnabled bool
	ReminderTime    string // wall-clock HH:mm, empty means null
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Entry is one (habit, local date) completion/increment row.
type Entry struct {
	ID        string
	HabitID   string
	Date      time.Time
	Value     int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// EntryView is the wire shape of one entry inside a habit.
type EntryView struct {
	Date  string `json:"date"`
	Value int    `json:"value"`
}

// HabitView is the wire shape returned to clients.
type HabitView struct {
	ID              string      `json:"id"`
	Title           string      `json:"title"`
	IconKey         string      `json:"iconKey"`
	Category        Category    `json:"category"`
	Mode            Mode        `json:"mode"`
	ScheduleLabel   string      `json:"scheduleLabel"`
	Target          *int        `json:"target"`
	TargetUnit      string      `json:"targetUnit"`
	IsPinned        bool        `json:"isPinned"`
	Source          Source      `json:"source"`
	Status          Status      `json:"status"`
	StartDate       string      `json:"startDate"`
	ReminderEnabled bool        `json:"reminderEnabled"`
	ReminderTime    *string     `json:"reminderTime"`
	Streak          int         `json:"streak"`
	DoneToday       bool        `json:"doneToday"`
	Entries         []EntryView `json:"entries"`
}

// Dashboard is the GET /habits response: today's prayer checklist plus habits.
type Dashboard struct {
	Prayers PrayerChecklist `json:"prayers"`
	Habits  []HabitView     `json:"habits"`
}

// Streak is an aggregated streak: how many consecutive done days end at today
// (or yesterday when today is not done), plus whether today itself is done.
type Streak struct {
	Count     int
	DoneToday bool
}

// EntryResult is the PUT /habits/:id/entries/:date response.
type EntryResult struct {
	ID     string `json:"id"`
	Date   string `json:"date"`
	Value  int    `json:"value"`
	Done   bool   `json:"done"`
	Streak int    `json:"streak"`
}
