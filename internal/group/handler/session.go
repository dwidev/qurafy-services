package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	grouventity "qurafy-services/internal/group/entity"
	"qurafy-services/internal/group/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

// versePositionBody adalah posisi surah/ayat dari klien pada sesi baca grup.
type versePositionBody struct {
	Surah int `json:"surah"`
	Verse int `json:"verse"`
}

// createGroupSessionRequest adalah body POST /groups/{groupId}/sessions (§6.19).
type createGroupSessionRequest struct {
	SlotID          string             `json:"slotId"`
	Start           versePositionBody  `json:"start"`
	End             *versePositionBody `json:"end"`
	StartedAt       string             `json:"startedAt"`
	EndedAt         string             `json:"endedAt"`
	DurationSeconds *int               `json:"durationSeconds"`
	RequestID       *string            `json:"requestId"`
}

// CreateSession — POST /groups/{groupId}/sessions. Mencatat sesi baca satu
// anggota (BR-GROUP-11/12): porsi yang ditutup seluruhnya menjadi 'done' dan
// progres kolektif grup bergerak.
func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request createGroupSessionRequest
	if !decodeBody(w, r, &request) {
		return
	}

	startedAt, err := parseOptionalRFC3339(request.StartedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedAt must be an RFC3339 timestamp"))
		return
	}

	var endedAt *time.Time
	if strings.TrimSpace(request.EndedAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(request.EndedAt))
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be an RFC3339 timestamp"))
			return
		}
		endedAt = &parsed
	}

	input := usecase.CreateGroupSessionInput{
		GroupID:         chi.URLParam(r, "groupId"),
		UserID:          userID,
		SlotID:          strings.TrimSpace(request.SlotID),
		Start:           grouventity.VersePosition{Surah: request.Start.Surah, Verse: request.Start.Verse},
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationSeconds: request.DurationSeconds,
		RequestID:       request.RequestID,
	}
	if request.End != nil {
		input.End = &grouventity.VersePosition{Surah: request.End.Surah, Verse: request.End.Verse}
	}

	result, err := h.groups.CreateGroupSession(r.Context(), input)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Success(w, http.StatusCreated, result)
}

// SessionHistory — GET /groups/{groupId}/sessions. Riwayat sesi baca grup,
// menghormati consent anggota (BR-GROUP-1).
func (h *Handler) SessionHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	sessions, err := h.groups.GroupSessionHistory(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Success(w, http.StatusOK, map[string]any{"sessions": sessions})
}

// parseOptionalRFC3339 mengurai timestamp RFC3339; kosong → waktu sekarang.
func parseOptionalRFC3339(raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Now().UTC(), nil
	}
	return time.Parse(time.RFC3339, trimmed)
}
