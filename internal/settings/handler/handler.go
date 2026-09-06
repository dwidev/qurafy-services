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
	Theme               *string `json:"theme"`
	ReaderMode          *string `json:"reader_mode"`
	ArabicFontSize      *int    `json:"arabic_font_size"`
	ShowTranslation     *bool   `json:"show_translation"`
	ShowTransliteration *bool   `json:"show_transliteration"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	settings, err := h.settings.GetSettings(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, settings, err)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	var request updateSettingsRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	settings, err := h.settings.UpdateSettings(r.Context(), usecase.UpdateSettingsInput{
		UserID:              userID,
		Theme:               request.Theme,
		ReaderMode:          request.ReaderMode,
		ArabicFontSize:      request.ArabicFontSize,
		ShowTranslation:     request.ShowTranslation,
		ShowTransliteration: request.ShowTransliteration,
	})
	httpresponse.Respond(w, http.StatusOK, settings, err)
}
