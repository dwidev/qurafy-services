package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/user/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	timezone *usecase.Service
}

func New(timezone *usecase.Service) *Handler {
	return &Handler{timezone: timezone}
}

type updateTimezoneRequest struct {
	Timezone string `json:"timezone"`
}

func (h *Handler) GetTimezone(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	tz, err := h.timezone.GetTimezone(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, tz, err, r.Context())
}

func (h *Handler) UpdateTimezone(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var request updateTimezoneRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	tz, err := h.timezone.UpdateTimezone(r.Context(), userID, request.Timezone)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, tz, nil, r.Context())
}
