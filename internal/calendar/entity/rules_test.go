package entity

import (
	"testing"
	"time"
)

func strPtr(s string) *string { return &s }

func TestPersonalDayStatus(t *testing.T) {
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)

	tests := []struct {
		name         string
		storedStatus *string
		date         time.Time
		today        time.Time
		paused       bool
		want         string
	}{
		{
			name:  "kemarin tanpa status tersimpan jadi missed",
			date:  today.AddDate(0, 0, -1),
			today: today,
			want:  "missed",
		},
		{
			name:  "hari ini tanpa status tersimpan jadi today",
			date:  today,
			today: today,
			want:  "today",
		},
		{
			name:  "besok tanpa status tersimpan jadi upcoming",
			date:  today.AddDate(0, 0, 1),
			today: today,
			want:  "upcoming",
		},
		{
			name:         "status completed tersimpan dipakai apa adanya",
			storedStatus: strPtr("completed"),
			date:         today.AddDate(0, 0, -3),
			today:        today,
			want:         "completed",
		},
		{
			name:         "status missed tersimpan dipakai apa adanya",
			storedStatus: strPtr("missed"),
			date:         today.AddDate(0, 0, -3),
			today:        today,
			want:         "missed",
		},
		{
			name:         "jeda menimpa missed (BR-CAL-5)",
			storedStatus: nil,
			date:         today.AddDate(0, 0, -1),
			today:        today,
			paused:       true,
			want:         "paused",
		},
		{
			name:         "jeda menimpa status tersimpan",
			storedStatus: strPtr("completed"),
			date:         today,
			today:        today,
			paused:       true,
			want:         "paused",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := PersonalDayStatus(tt.storedStatus, tt.date, tt.today, tt.paused)
			if got != tt.want {
				t.Errorf("PersonalDayStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGroupDayStatus(t *testing.T) {
	today := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)

	done := GroupSlot{Status: "done"}
	taken := GroupSlot{Status: "taken"}

	tests := []struct {
		name      string
		isStarted bool
		slots     []GroupSlot
		date      time.Time
		want      string
	}{
		{
			name:      "grup belum mulai selalu paused",
			isStarted: false,
			slots:     nil,
			date:      today.AddDate(0, 0, -5),
			want:      "paused",
		},
		{
			name:      "belum mulai walau sudah ada porsi",
			isStarted: false,
			slots:     []GroupSlot{taken},
			date:      today,
			want:      "paused",
		},
		{
			name:      "semua porsi done jadi completed",
			isStarted: true,
			slots:     []GroupSlot{done, done},
			date:      today.AddDate(0, 0, -2),
			want:      "completed",
		},
		{
			name:      "sebagian done di hari lampau jadi partial",
			isStarted: true,
			slots:     []GroupSlot{done, taken},
			date:      today.AddDate(0, 0, -2),
			want:      "partial",
		},
		{
			name:      "tidak ada yang done di hari lampau jadi missed",
			isStarted: true,
			slots:     []GroupSlot{taken, taken},
			date:      today.AddDate(0, 0, -2),
			want:      "missed",
		},
		{
			name:      "hari ini tanpa done jadi today",
			isStarted: true,
			slots:     []GroupSlot{taken},
			date:      today,
			want:      "today",
		},
		{
			name:      "hari ini sebagian done jadi partial",
			isStarted: true,
			slots:     []GroupSlot{done, taken},
			date:      today,
			want:      "partial",
		},
		{
			name:      "hari depan jadi upcoming",
			isStarted: true,
			slots:     []GroupSlot{taken},
			date:      today.AddDate(0, 0, 3),
			want:      "upcoming",
		},
		{
			name:      "hari depan tanpa porsi tetap upcoming",
			isStarted: true,
			slots:     nil,
			date:      today.AddDate(0, 0, 3),
			want:      "upcoming",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := GroupDayStatus(tt.isStarted, tt.slots, tt.date, today)
			if got != tt.want {
				t.Errorf("GroupDayStatus() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGroupSlot_ShouldEmit(t *testing.T) {
	me := "user-1"
	other := "user-2"

	tests := []struct {
		name   string
		slot   GroupSlot
		userID string
		want   bool
	}{
		{
			name:   "porsi milikku selalu tampil",
			slot:   GroupSlot{AssigneeID: &me, OpenForRelay: false},
			userID: me,
			want:   true,
		},
		{
			name:   "porsi terbuka milik orang lain tampil",
			slot:   GroupSlot{AssigneeID: &other, OpenForRelay: true},
			userID: me,
			want:   true,
		},
		{
			name:   "porsi tertutup milik orang lain disembunyikan",
			slot:   GroupSlot{AssigneeID: &other, OpenForRelay: false},
			userID: me,
			want:   false,
		},
		{
			name:   "porsi belum dipegang tapi terbuka tampil",
			slot:   GroupSlot{AssigneeID: nil, OpenForRelay: true},
			userID: me,
			want:   true,
		},
		{
			name:   "porsi belum dipegang dan tertutup disembunyikan",
			slot:   GroupSlot{AssigneeID: nil, OpenForRelay: false},
			userID: me,
			want:   false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.slot.ShouldEmit(tt.userID); got != tt.want {
				t.Errorf("ShouldEmit() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestJuzLabelFor(t *testing.T) {
	tests := []struct {
		name  string
		surah int
		ayah  int
		want  int
	}{
		// Awal juz tetap benar.
		{name: "awal juz 1", surah: 1, ayah: 1, want: 1},
		{name: "awal juz 2", surah: 2, ayah: 142, want: 2},
		{name: "awal juz 29", surah: 67, ayah: 1, want: 29},
		{name: "awal juz 30", surah: 78, ayah: 1, want: 30},
		// BR-CAL-7: ayat di tengah juz tetap menunjuk juz-nya.
		{name: "tengah juz 2", surah: 2, ayah: 150, want: 2},
		{name: "ayat kedua juz 1", surah: 1, ayah: 2, want: 1},
		// Data nyata plan "Khatam ke 2 - 2026".
		{name: "66:1 masuk juz 28", surah: 66, ayah: 1, want: 28},
		{name: "48:24 masuk juz 26", surah: 48, ayah: 24, want: 26},
		{name: "69:31 masuk juz 29", surah: 69, ayah: 31, want: 29},
		// Ayat terakhir mushaf.
		{name: "114:6 masuk juz 30", surah: 114, ayah: 6, want: 30},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := JuzLabelFor(tt.surah, tt.ayah)
			if got == nil {
				t.Fatalf("JuzLabelFor(%d, %d) = nil, want juz %d", tt.surah, tt.ayah, tt.want)
			}
			if got.Juz != tt.want {
				t.Errorf("juz = %d, want %d", got.Juz, tt.want)
			}
		})
	}
}

// Ayat di luar mushaf tidak boleh menghasilkan strip palsu.
func TestJuzLabelFor_OutOfRange(t *testing.T) {
	for _, c := range []struct{ surah, ayah int }{
		{0, 1}, {115, 1}, {2, 0}, {2, 300}, {1, 8},
	} {
		if got := JuzLabelFor(c.surah, c.ayah); got != nil {
			t.Errorf("JuzLabelFor(%d, %d) = %+v, want nil", c.surah, c.ayah, got)
		}
	}
}
