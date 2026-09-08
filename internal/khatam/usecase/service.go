package usecase

import (
	"qurafy-services/internal/khatam/repository"
	"qurafy-services/pkg/database"
	redispkg "qurafy-services/pkg/redis"
)

type Service struct {
	plans     repository.PlanRepository
	schedules repository.ScheduleRepository
	sessions  repository.SessionRepository
	tx        database.TxBeginner
	cache     redispkg.Store
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{plans: plans, schedules: schedules, sessions: sessions, tx: tx, cache: cache}
}
