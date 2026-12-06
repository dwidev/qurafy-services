package handler

import (
	"log/slog"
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
	logger *slog.Logger
}

// relaySlotsDefaultLimit adalah jumlah porsi per halaman bawaan untuk papan
// giliran penuh (§3.20.4). Berbeda dari DefaultLimit paket pagination (10)
// karena papan lebih nyaman dibaca dalam satuan lebih besar.
const relaySlotsDefaultLimit = 20

// New builds the group handler.
func New(groups *usecase.Service) *Handler {
	return &Handler{groups: groups, logger: slog.Default()}
}

// WithLogger swaps the logger. The default is the process logger so a missed
// client timestamp is observable without any extra wiring.
func (h *Handler) WithLogger(logger *slog.Logger) *Handler {
	if logger != nil {
		h.logger = logger
	}

	return h
}

// userID mengambil pemanggil dari konteks, atau menulis 401 dan mengembalikan
// false bila tidak ada. Semua endpoint grup butuh Auth (§6).
func (h *Handler) userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return "", false
	}

	return userID, true
}
