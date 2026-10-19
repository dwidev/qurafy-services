package entity

import "testing"

func intPtr(v int) *int { return &v }

func TestGroupInfoRow_DailyTargetPages(t *testing.T) {
	tests := []struct {
		name string
		row  GroupInfoRow
		want int
	}{
		{
			name: "no target set yet",
			row:  GroupInfoRow{SlotCount: 5},
			want: 0,
		},
		{
			name: "no slots yet",
			row: GroupInfoRow{
				TargetStartSurah: intPtr(1), TargetStartAyah: intPtr(1),
				TargetEndSurah: intPtr(2), TargetEndAyah: intPtr(141),
				SlotCount: 0,
			},
			want: 0,
		},
		{
			name: "partial target (end missing)",
			row: GroupInfoRow{
				TargetStartSurah: intPtr(1), TargetStartAyah: intPtr(1),
				SlotCount: 5,
			},
			want: 0,
		},
		{
			// Al-Fatihah(7) + Al-Baqarah 1..141(141) = 148 ayat, 5 porsi
			// → ceil(148/5)=30 ayat/porsi ÷ 10 = 3 halaman
			name: "juz 1 split into 5 portions",
			row: GroupInfoRow{
				TargetStartSurah: intPtr(1), TargetStartAyah: intPtr(1),
				TargetEndSurah: intPtr(2), TargetEndAyah: intPtr(141),
				SlotCount: 5,
			},
			want: 3,
		},
		{
			// Porsi sangat kecil tetap minimal 1 halaman, tidak pernah 0.
			name: "tiny portion floors at one page",
			row: GroupInfoRow{
				TargetStartSurah: intPtr(1), TargetStartAyah: intPtr(1),
				TargetEndSurah: intPtr(1), TargetEndAyah: intPtr(2),
				SlotCount: 1,
			},
			want: 1,
		},
		{
			name: "inverted range yields zero",
			row: GroupInfoRow{
				TargetStartSurah: intPtr(2), TargetStartAyah: intPtr(141),
				TargetEndSurah: intPtr(1), TargetEndAyah: intPtr(1),
				SlotCount: 5,
			},
			want: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.row.DailyTargetPages(); got != tt.want {
				t.Errorf("DailyTargetPages() = %d, want %d", got, tt.want)
			}
		})
	}
}
