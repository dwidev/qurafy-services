package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/settings/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	settings *usecase.Service
}

func New(settings *usecase.Service) *Handler {
	return &Handler{settings: settings}
}

type updateSettingsRequest struct {
	Theme                      *string         `json:"theme"`
	ReaderMode                 *string         `json:"readerMode"`
	ArabicFontSize             *int            `json:"arabicFontSize"`
	ArabicFontFamily           *string         `json:"arabicFontFamily"`
	RecitationID               *int            `json:"recitationId"`
	ShowTranslation            *bool           `json:"showTranslation"`
	ShowTransliteration        *bool           `json:"showTransliteration"`
	ShowTajweed                *bool           `json:"showTajweed"`
	MushafTheme                json.RawMessage `json:"mushafTheme"`
	Language                   *string         `json:"language"`
	Gender                     json.RawMessage `json:"gender"`
	DailyTargetMinutes         json.RawMessage `json:"dailyTargetMinutes"`
	HaidEnabled                *bool           `json:"haidEnabled"`
	HaidQuranNotice            *bool           `json:"haidQuranNotice"`
	PeriodLengthDays           json.RawMessage `json:"periodLengthDays"`
	ProfileOnboardingCompleted *bool           `json:"profileOnboardingCompleted"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	settings, err := h.settings.GetSettings(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, settings, err, r.Context())
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var request updateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	var mushafTheme *string
	if request.MushafTheme != nil {
		if string(request.MushafTheme) == "null" {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "mushafTheme must not be null"), r.Context())
			return
		}

		var value string
		if err := json.Unmarshal(request.MushafTheme, &value); err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "mushafTheme must be a string"), r.Context())
			return
		}

		mushafTheme = &value
	}

	var gender *string
	clearGender := false
	if request.Gender != nil {
		if string(request.Gender) == "null" {
			clearGender = true
		} else {
			var value string
			if err := json.Unmarshal(request.Gender, &value); err != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "gender must be male, female, or null"), r.Context())
				return
			}
			gender = &value
		}
	}

	var dailyTargetMinutes *int
	clearDailyTarget := false
	if request.DailyTargetMinutes != nil {
		if string(request.DailyTargetMinutes) == "null" {
			clearDailyTarget = true
		} else {
			var value int
			if err := json.Unmarshal(request.DailyTargetMinutes, &value); err != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "dailyTargetMinutes must be an integer or null"), r.Context())
				return
			}
			dailyTargetMinutes = &value
		}
	}

	var periodLengthDays *int
	clearPeriodLength := false
	if request.PeriodLengthDays != nil {
		if string(request.PeriodLengthDays) == "null" {
			clearPeriodLength = true
		} else {
			var value int
			if err := json.Unmarshal(request.PeriodLengthDays, &value); err != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "periodLengthDays must be an integer or null"), r.Context())
				return
			}
			periodLengthDays = &value
		}
	}

	_, err := h.settings.UpdateSettings(r.Context(), usecase.UpdateSettingsInput{
		UserID:                     userID,
		Theme:                      request.Theme,
		ReaderMode:                 request.ReaderMode,
		ArabicFontSize:             request.ArabicFontSize,
		ArabicFontFamily:           request.ArabicFontFamily,
		RecitationID:               request.RecitationID,
		ShowTranslation:            request.ShowTranslation,
		ShowTransliteration:        request.ShowTransliteration,
		ShowTajweed:                request.ShowTajweed,
		MushafTheme:                mushafTheme,
		Language:                   request.Language,
		Gender:                     gender,
		ClearGender:                clearGender,
		DailyTargetMinutes:         dailyTargetMinutes,
		ClearDailyTargetMinutes:    clearDailyTarget,
		HaidEnabled:                request.HaidEnabled,
		HaidQuranNotice:            request.HaidQuranNotice,
		PeriodLengthDays:           periodLengthDays,
		ClearPeriodLengthDays:      clearPeriodLength,
		ProfileOnboardingCompleted: request.ProfileOnboardingCompleted,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success update user settings")
}
