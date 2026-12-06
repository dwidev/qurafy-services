package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/group/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/timeutil"
)

type createGroupRequest struct {
	Name          string   `json:"name"`
	Mode          string   `json:"mode"`
	StartDate     string   `json:"startDate"`
	TargetDate    string   `json:"targetDate"`
	Timezone      string   `json:"timezone"`
	InviteUserIDs []string `json:"inviteUserIds"`
	AutoJoin      bool     `json:"autoJoin"`
	StartJuz      int      `json:"startJuz"`
	StartSurah    int      `json:"startSurah"`
}

// Create — POST /groups. Pembuat otomatis host & anggota pertama (§6.2).
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request createGroupRequest
	if !decodeBody(w, r, &request) {
		return
	}

	targetDate, err := timeutil.ParseDate(strings.TrimSpace(request.TargetDate))
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"), r.Context())
		return
	}

	// startDate opsional: kosong = mulai hari ini (host bisa start kapan saja);
	// tanggal ke depan = grup terkunci sampai tanggal itu lalu mulai otomatis.
	var startDate time.Time
	if s := strings.TrimSpace(request.StartDate); s != "" {
		startDate, err = timeutil.ParseDate(s)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD"), r.Context())
			return
		}
	}

	group, err := h.groups.CreateGroup(r.Context(), usecase.CreateGroupInput{
		HostUserID:    userID,
		Name:          request.Name,
		Mode:          request.Mode,
		StartDate:     startDate,
		TargetDate:    targetDate,
		Timezone:      request.Timezone,
		InviteUserIDs: request.InviteUserIDs,
		AutoJoin:      request.AutoJoin,
		StartJuz:      request.StartJuz,
		StartSurah:    request.StartSurah,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusCreated, group)
}

// startGroupRequest adalah body POST /groups/{groupId}/start.
//   - `force`: drop anggota pending (setelah 409 GROUP_MEMBERS_PENDING).
//   - `startNow`: buka kunci grup berjadwal & mulai sekarang (setelah 409
//     GROUP_START_LOCKED).
//
// Keduanya opsional; body kosong = start biasa.
type startGroupRequest struct {
	Force    bool `json:"force"`
	StartNow bool `json:"startNow"`
}

// Start — POST /groups/{groupId}/start. Host saja (§6.5).
//
// Body OPSIONAL: klien boleh memanggil tanpa body (start biasa) atau dengan
// `{"force":true}` setelah menerima 409 GROUP_MEMBERS_PENDING, dan/atau
// `{"startNow":true}` setelah 409 GROUP_START_LOCKED. Body kosong diperlakukan
// sebagai semua flag false, bukan sebagai JSON rusak.
func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request startGroupRequest
	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
			return
		}
	}

	group, err := h.groups.Start(r.Context(), chi.URLParam(r, "groupId"), userID, usecase.StartOptions{
		Force:    request.Force,
		StartNow: request.StartNow,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, group)
}

// TakeSlot — POST /groups/{groupId}/relay-slots/{slotId}/take (§6.6).
func (h *Handler) TakeSlot(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	slot, err := h.groups.TakeSlot(r.Context(), chi.URLParam(r, "groupId"), chi.URLParam(r, "slotId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, slot)
}

type updateGroupRequest struct {
	Name       *string `json:"name"`
	TargetDate *string `json:"targetDate"`
}

// RegenerateRelay — POST /groups/{groupId}/relay-slots/regenerate. Host saja
// (§6.6b). Membangun ulang papan giliran BESOK ke depan memakai komposisi
// anggota aktif terkini, sehingga porsi yang ditinggal anggota lama (open)
// dibagi ulang ke anggota yang masih ada dan jumlah porsi/hari menyesuaikan
// jumlah anggota aktif. Mengembalikan Detail terbaru.
func (h *Handler) RegenerateRelay(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	detail, err := h.groups.RegenerateRelay(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, detail)
}

// UpdateSettings — PATCH /groups/{groupId}. Host saja; mode terkunci (§6.9).
func (h *Handler) UpdateSettings(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request updateGroupRequest
	if !decodeBody(w, r, &request) {
		return
	}

	var targetDate *time.Time
	if request.TargetDate != nil {
		parsed, err := timeutil.ParseDate(strings.TrimSpace(*request.TargetDate))
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"), r.Context())
			return
		}
		targetDate = &parsed
	}

	group, err := h.groups.UpdateSettings(r.Context(), chi.URLParam(r, "groupId"), userID, request.Name, targetDate)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, group)
}

type privacyRequest struct {
	VisibilityOn bool `json:"visibilityOn"`
}

// UpdatePrivacy — PUT /groups/{groupId}/privacy. Consent diri sendiri (§6.10).
func (h *Handler) UpdatePrivacy(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request privacyRequest
	if !decodeBody(w, r, &request) {
		return
	}

	if err := h.groups.UpdatePrivacy(r.Context(), chi.URLParam(r, "groupId"), userID, request.VisibilityOn); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, map[string]bool{"visibilityOn": request.VisibilityOn})
}

// Leave — DELETE /groups/{groupId}/membership. Keluar grup (§6.11).
func (h *Handler) Leave(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	if err := h.groups.Leave(r.Context(), chi.URLParam(r, "groupId"), userID); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}

// Restore — POST /groups/{groupId}/restore. Pulihkan grup arsip (§6.12).
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	group, err := h.groups.Restore(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, group)
}

// Delete — DELETE /groups/{groupId}?confirm=true. Hapus grup PERMANEN (hard
// delete): anggota keluar otomatis, seluruh porsi & undangan terhapus. Host saja.
// Wajib `confirm=true` supaya tidak terhapus karena kesalahan.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	confirm := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("confirm")), "true")

	if err := h.groups.DeleteGroup(r.Context(), chi.URLParam(r, "groupId"), userID, confirm); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}

// AcceptInvitation — POST /groups/{groupId}/invitations/accept. Terima undangan
// pending → jadi anggota aktif (§6.17). Kapasitas dicek ulang saat ini; bila
// grup penuh, `409 GROUP_FULL`.
func (h *Handler) AcceptInvitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	group, err := h.groups.AcceptInvitation(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, group)
}

// RejectInvitation — POST /groups/{groupId}/invitations/reject. Tolak undangan
// pending (§6.17).
func (h *Handler) RejectInvitation(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	if err := h.groups.RejectInvitation(r.Context(), chi.URLParam(r, "groupId"), userID); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}
