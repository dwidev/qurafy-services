package handler

import (
	"net/http"
	"strings"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/milestone/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	milestones *usecase.Service
}

func New(milestones *usecase.Service) *Handler {
	return &Handler{milestones: milestones}
}

// Get returns the lifetime milestone snapshot. It is intentionally not gated
// by subscription tier; the data is free for every reader.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	progress, err := h.milestones.Get(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, progress, nil, r.Context())
}
