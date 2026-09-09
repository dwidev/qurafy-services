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
	newTx     func(database.Tx) repository.KhatamTx
	cache     redispkg.Store
}

func New(
	plans repository.PlanRepository,
	schedules repository.ScheduleRepository,
	sessions repository.SessionRepository,
	tx database.TxBeginner,
	cache redispkg.Store,
) *Service {
	return &Service{
		plans:     plans,
		schedules: schedules,
		sessions:  sessions,
		tx:        tx,
		newTx: func(txn database.Tx) repository.KhatamTx {
			if txn == nil {
				return nil
			}
			return repository.NewKhatamTx(txn.PgxTx())
		},
		cache: cache,
	}
}
