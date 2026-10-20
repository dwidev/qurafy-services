package usecase

import (
	"time"

	"qurafy-services/internal/calendar/entity"
	"qurafy-services/pkg/timeutil"
)

// todayFunc mengembalikan "hari ini" pada zona waktu tertentu sebagai tanggal
// murni (00:00 UTC, sama seperti timeutil.TodayIn). Dibuat sebagai seam agar
// usecase bisa diuji tanpa bergantung pada jam dinding — lihat R6 di
// docs/features/calendar.md.
type todayFunc func(loc *time.Location) time.Time

type Service struct {
	source entity.Source
	today  todayFunc
}

func New(source entity.Source) *Service {
	return &Service{source: source, today: timeutil.TodayIn}
}

// WithToday mengganti sumber "hari ini". Hanya dipakai test.
func (s *Service) WithToday(fn todayFunc) *Service {
	s.today = fn
	return s
}
