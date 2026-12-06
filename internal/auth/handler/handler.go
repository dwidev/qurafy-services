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
	IDToken string `json:"idToken"`
}
type refreshRequest struct {
	RefreshToken string `json:"refreshToken"`
}

func (h *Handler) Google(w http.ResponseWriter, r *http.Request) {
	var request googleRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil || strings.TrimSpace(request.IDToken) == "" {
		httpresponse.AppError(w, apperror.ErrGoogleTokenRequired, r.Context())
		return
	}
	pair, err := h.auth.GoogleLogin(r.Context(), request.IDToken)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}
	httpresponse.Success(w, http.StatusOK, pair)
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	if json.NewDecoder(r.Body).Decode(&request) != nil || request.RefreshToken == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "refreshToken is required"), r.Context())
		return
	}
	pair, err := h.auth.Refresh(r.Context(), request.RefreshToken)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}
	httpresponse.Success(w, http.StatusOK, pair)
}

func (h *Handler) DeleteAccount(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "true" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "confirm=true is required"), r.Context())
		return
	}

	access := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	userID := appmiddleware.UserID(r.Context())
	if userID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrUnauthorized, "authenticated user is required"), r.Context())
		return
	}

	if err := h.auth.DeleteAccount(r.Context(), userID, access); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	var request refreshRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	access := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	userID := appmiddleware.UserID(r.Context())
	if userID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrUnauthorized, "authenticated user is required"), r.Context())
		return
	}
	if err := h.auth.Logout(r.Context(), userID, request.RefreshToken, access); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
