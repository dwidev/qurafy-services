package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"qurafy-services/internal/auth/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct{ auth *usecase.Service }

func New(auth *usecase.Service) *Handler { return &Handler{auth: auth} }

type googleRequest struct {
	IDToken string `json:"id_token"`
}
type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) Google(w http.ResponseWriter, r *http.Request) {
	var request googleRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil || strings.TrimSpace(request.IDToken) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "id_token is required"))
		return
	}
	pair, err := h.auth.GoogleLogin(r.Context(), request.IDToken)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}
	httpresponse.JSON(w, 200, pair)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil || request.RefreshToken == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "refresh_token is required"))
		return
	}
	pair, err := h.auth.Refresh(r.Context(), request.RefreshToken)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}
	httpresponse.JSON(w, 200, pair)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	access := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	userID := appmiddleware.UserID(r.Context())
	if userID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrUnauthorized, "authenticated user is required"))
		return
	}
	if err := h.auth.Logout(r.Context(), userID, request.RefreshToken, access); err != nil {
		httpresponse.AppError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
