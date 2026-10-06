package handler

import (
	"net/http"
	"strings"

	"qurafy-services/internal/group/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

// Handler menerjemahkan HTTP ↔ usecase untuk Khatam Bareng (Khatam Group).
// Tidak ada aturan bisnis di sini: hanya parsing, validasi bentuk, dan format.
type Handler struct {
	groups *usecase.Service
}

// New builds the group handler.
func New(groups *usecase.Service) *Handler {
	return &Handler{groups: groups}
}

// userID mengambil pemanggil dari konteks, atau menulis 401 dan mengembalikan
// false bila tidak ada. Semua endpoint grup butuh Auth (§6).
func (h *Handler) userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return "", false
	}

	return userID, true
}
