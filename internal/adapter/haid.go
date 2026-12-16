package adapter

import (
	"context"
	"time"

	haidusecase "qurafy-services/internal/haid/usecase"
	khatamusecase "qurafy-services/internal/khatam/usecase"
)

// HaidPlanFinisher bridges the haid finish choice to the khatam plan rebuild
// without either domain importing the other.
type HaidPlanFinisher struct {
	khatam *khatamusecase.Service
}

func NewHaidPlanFinisher(khatam *khatamusecase.Service) *HaidPlanFinisher {
	return &HaidPlanFinisher{khatam: khatam}
}

func (a *HaidPlanFinisher) FinishHaidPause(ctx context.Context, userID, periodID string, startedOn, endedOn time.Time, choice string) error {
	return a.khatam.FinishHaidPause(ctx, khatamusecase.FinishHaidPauseInput{
		UserID:    userID,
		PeriodID:  periodID,
		StartedOn: startedOn,
		EndedOn:   endedOn,
		Choice:    khatamusecase.HaidPlanChoice(choice),
	})
}

// KhatamHaidState exposes the haid tracker's open period to the khatam plan
// payload as its derived haidPause state.
type KhatamHaidState struct {
	haid *haidusecase.Service
}

func NewKhatamHaidState(haid *haidusecase.Service) *KhatamHaidState {
	return &KhatamHaidState{haid: haid}
}

func (a *KhatamHaidState) ActiveHaid(ctx context.Context, userID string) (khatamusecase.ActiveHaidState, bool, error) {
	active, found, err := a.haid.ActivePause(ctx, userID)
	if err != nil || !found {
		return khatamusecase.ActiveHaidState{}, found, err
	}
	return khatamusecase.ActiveHaidState{
		PeriodID:      active.PeriodID,
		StartedOn:     active.StartedOn,
		ExpectedEndOn: active.ExpectedEndOn,
	}, true, nil
}
