package repository

import "testing"

func TestVerseBismillahPre(t *testing.T) {
	tests := []struct {
		name        string
		surahID     int
		verseNumber int
		want        bool
	}{
		{"first verse of Al-Baqarah", 2, 1, true},
		{"first verse of An-Nas", 114, 1, true},
		{"first verse of Al-Fatihah is the bismillah itself", 1, 1, false},
		{"first verse of At-Tawbah has no bismillah", 9, 1, false},
		{"later verse of Al-Baqarah", 2, 2, false},
		{"mid-surah verse", 36, 40, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := verseBismillahPre(tt.surahID, tt.verseNumber); got != tt.want {
				t.Errorf("verseBismillahPre(%d, %d) = %v, want %v", tt.surahID, tt.verseNumber, got, tt.want)
			}
		})
	}
}
