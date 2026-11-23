package main

import (
	"context"
	"testing"
	"time"
)

// Jam jadwal dibaca sebagai durasi harian supaya seragam dengan tipe waktu lain
// di paket ini.
func TestParseDailyAt(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		wantDur time.Duration
		wantSet bool
		wantErr bool
	}{
		{name: "kosong berarti tanpa jadwal", input: "", wantSet: false},
		{name: "tengah malam diterima", input: "00:00", wantDur: 0, wantSet: true},
		{name: "jam kerja", input: "09:30", wantDur: 9*time.Hour + 30*time.Minute, wantSet: true},
		{name: "menjelang tengah malam", input: "23:59", wantDur: 23*time.Hour + 59*time.Minute, wantSet: true},
		{name: "jam di luar rentang", input: "25:00", wantErr: true},
		{name: "menit di luar rentang", input: "00:99", wantErr: true},
		{name: "bukan angka", input: "tengah malam", wantErr: true},
		{name: "tanpa titik dua", input: "0900", wantErr: true},
		{name: "detik tidak didukung", input: "09:30:15", wantErr: true},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dur, set, err := parseDailyAt(c.input)

			if c.wantErr {
				if err == nil {
					t.Fatalf("parseDailyAt(%q) seharusnya gagal, tapi berhasil", c.input)
				}
				return
			}

			if err != nil {
				t.Fatalf("parseDailyAt(%q) gagal tak terduga: %v", c.input, err)
			}
			if set != c.wantSet {
				t.Errorf("set = %v, ingin %v", set, c.wantSet)
			}
			if dur != c.wantDur {
				t.Errorf("durasi = %v, ingin %v", dur, c.wantDur)
			}
		})
	}
}

// nextDailyRun menentukan kapan sync berikutnya. Meleset satu menit saja di sini
// berarti sync berjalan di jam yang salah setiap hari, jadi semua batas
// diperiksa.
func TestNextDailyRun(t *testing.T) {
	const midnight = time.Duration(0)

	cases := []struct {
		name string
		now  time.Time
		hour time.Duration
		want time.Time
	}{
		{
			name: "siang menuju tengah malam berikutnya",
			now:  time.Date(2026, 10, 30, 15, 0, 0, 0, WIBTimeZone),
			hour: midnight,
			want: time.Date(2026, 10, 31, 0, 0, 0, 0, WIBTimeZone),
		},
		{
			name: "lewat tengah malam sedikit berarti besok",
			now:  time.Date(2026, 10, 30, 0, 1, 0, 0, WIBTimeZone),
			hour: midnight,
			want: time.Date(2026, 10, 31, 0, 0, 0, 0, WIBTimeZone),
		},
		{
			// Tepat pada jam jadwal harus dianggap sudah lewat, supaya tidak
			// terjebak di detik yang sama tanpa pernah jalan.
			name: "tepat pada jam jadwal berarti besok",
			now:  time.Date(2026, 10, 30, 0, 0, 0, 0, WIBTimeZone),
			hour: midnight,
			want: time.Date(2026, 10, 31, 0, 0, 0, 0, WIBTimeZone),
		},
		{
			name: "sebelum jam jadwal berarti hari ini",
			now:  time.Date(2026, 10, 30, 8, 0, 0, 0, WIBTimeZone),
			hour: 9 * time.Hour,
			want: time.Date(2026, 10, 30, 9, 0, 0, 0, WIBTimeZone),
		},
		{
			name: "setelah jam jadwal berarti besok",
			now:  time.Date(2026, 10, 30, 9, 0, 1, 0, WIBTimeZone),
			hour: 9 * time.Hour,
			want: time.Date(2026, 10, 31, 9, 0, 0, 0, WIBTimeZone),
		},
		{
			name: "akhir bulan pindah bulan",
			now:  time.Date(2026, 10, 31, 23, 0, 0, 0, WIBTimeZone),
			hour: midnight,
			want: time.Date(2026, 11, 1, 0, 0, 0, 0, WIBTimeZone),
		},
		{
			name: "akhir tahun pindah tahun",
			now:  time.Date(2026, 12, 31, 23, 0, 0, 0, WIBTimeZone),
			hour: midnight,
			want: time.Date(2027, 1, 1, 0, 0, 0, 0, WIBTimeZone),
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := nextDailyRun(c.now, c.hour)
			if !got.Equal(c.want) {
				t.Errorf("nextDailyRun = %v, ingin %v", got, c.want)
			}
			if !got.After(c.now) {
				t.Errorf("hasil %v harus setelah sekarang %v", got, c.now)
			}
		})
	}
}

// Jadwal dipatok WIB, bukan zona container. Container berjalan di UTC, jadi
// tanpa konversi ini sync akan jalan pukul 07:00 WIB alih-alih tengah malam.
func TestNextDailyRunUsesWIB(t *testing.T) {
	// 17:00 UTC tanggal 30 = tepat 00:00 WIB tanggal 31. Karena jam jadwal
	// dianggap sudah lewat saat sama persis, hasilnya 1 November — bukan
	// 31 Oktober. Ini yang mencegah sync berputar di detik yang sama.
	now := time.Date(2026, 10, 30, 17, 0, 0, 0, time.UTC).In(WIBTimeZone)
	got := nextDailyRun(now, 0)

	want := time.Date(2026, 11, 1, 0, 0, 0, 0, WIBTimeZone)
	if !got.Equal(want) {
		t.Fatalf("nextDailyRun = %v, ingin %v", got, want)
	}

	if h, _, _ := got.Clock(); h != 0 {
		t.Errorf("jam = %d, ingin 0 (tengah malam WIB)", h)
	}
}

// Kasus yang lebih mewakili kenyataan: container UTC yang baru start sore hari
// harus menunggu sampai tengah malam WIB, bukan tengah malam UTC.
func TestNextDailyRunFromUTCAfternoonWaitsForWIBNight(t *testing.T) {
	// 10:00 UTC tanggal 30 = 17:00 WIB tanggal 30.
	now := time.Date(2026, 10, 30, 10, 0, 0, 0, time.UTC).In(WIBTimeZone)
	got := nextDailyRun(now, 0)

	want := time.Date(2026, 10, 31, 0, 0, 0, 0, WIBTimeZone)
	if !got.Equal(want) {
		t.Fatalf("nextDailyRun = %v, ingin %v", got, want)
	}

	// Kalau salah memakai UTC polos, hasilnya jatuh di masa lampau dan sync
	// langsung jalan saat container start — bukan menunggu tengah malam.
	if !got.After(now) {
		t.Errorf("hasil %v harus setelah sekarang %v", got, now)
	}
}

// Menunggu harus bisa dipotong context, bukan menahan sampai jam jadwal.
func TestSleepUntilStopsOnContextCancel(t *testing.T) {
	done := make(chan bool, 1)
	ctx, cancel := context.WithCancel(context.Background())

	go func() {
		// Target jauh di masa depan: tanpa pemotongan context, test akan
		// menggantung berhari-hari.
		done <- sleepUntil(ctx, time.Now().Add(30*24*time.Hour))
	}()

	cancel()

	select {
	case result := <-done:
		if result {
			t.Error("sleepUntil mengembalikan true padahal context dibatalkan")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("sleepUntil tidak berhenti setelah context dibatalkan")
	}
}

// Target yang sudah lewat harus langsung dianggap selesai, tanpa menunggu.
func TestSleepUntilReturnsImmediatelyForPastTarget(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if !sleepUntil(ctx, time.Now().Add(-time.Hour)) {
		t.Error("sleepUntil untuk target lampau seharusnya true")
	}
}
