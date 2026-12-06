package handler

import (
	"net/http"
	"strings"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/recap/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	recap *usecase.Service
}

func New(recap *usecase.Service) *Handler {
	return &Handler{recap: recap}
}

func (h *Handler) GetWeeklyRecap(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	weekStart := r.URL.Query().Get("weekStart")
	if strings.TrimSpace(weekStart) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "weekStart query parameter is required"), r.Context())
		return
	}

	data, err := h.recap.GetWeeklyRecap(r.Context(), userID, weekStart)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil, r.Context())
}
