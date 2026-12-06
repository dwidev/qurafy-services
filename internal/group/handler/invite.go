package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/group/usecase"
	"qurafy-services/pkg/httpresponse"
)

// InviteInfo — GET /groups/{groupId}/invite. Host saja (§6.7).
func (h *Handler) InviteInfo(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	invite, err := h.groups.InviteInfo(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, invite)
}

// CloseInvite — POST /groups/{groupId}/invite/close. Grup tetap jalan (§6.7).
func (h *Handler) CloseInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	invite, err := h.groups.CloseInvite(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, invite)
}

// ReopenInvite — POST /groups/{groupId}/invite/reopen (§6.7).
func (h *Handler) ReopenInvite(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	invite, err := h.groups.ReopenInvite(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, invite)
}

type joinGroupRequest struct {
	Code               string `json:"code"`
	PersonalPlanAction string `json:"personalPlanAction"`
}

// Join — POST /groups/join. Gabung via kode/tautan (§6.8).
func (h *Handler) Join(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request joinGroupRequest
	if !decodeBody(w, r, &request) {
		return
	}

	result, err := h.groups.Join(r.Context(), usecase.JoinInput{
		UserID:             userID,
		Code:               request.Code,
		PersonalPlanAction: request.PersonalPlanAction,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, result)
}
