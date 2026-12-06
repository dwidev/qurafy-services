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
	ReadingSource   string             `json:"readingSource"`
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

	startedAt, err := h.resolveStartedAt(r, request.StartedAt)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	var endedAt *time.Time
	if strings.TrimSpace(request.EndedAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(request.EndedAt))
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be an RFC3339 timestamp"), r.Context())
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
		ReadingSource:   request.ReadingSource,
		RequestID:       request.RequestID,
	}
	if request.End != nil {
		input.End = &grouventity.VersePosition{Surah: request.End.Surah, Verse: request.End.Verse}
	}

	result, err := h.groups.CreateGroupSession(r.Context(), input)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusCreated, result)
}

// SlotSessionHistory — GET /groups/{groupId}/relay-slots/{slotId}/sessions.
// Meniru GET /tracker/khatam/schedules/:id/sessions: riwayat sesi SATU porsi.
func (h *Handler) SlotSessionHistory(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	history, err := h.groups.SlotSessionHistory(r.Context(), chi.URLParam(r, "groupId"), chi.URLParam(r, "slotId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, history)
}

// SlotShareSummary — GET /groups/{groupId}/relay-slots/{slotId}/share.
// Payload share card satu porsi: konteks grup/porsi + ringkasan sesi.
func (h *Handler) SlotShareSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	summary, err := h.groups.SlotShareSummary(r.Context(), chi.URLParam(r, "groupId"), chi.URLParam(r, "slotId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, summary)
}

// resolveStartedAt mengurai startedAt sesi grup.
//
// startedAt menentukan activityDate sesi (hari untuk streak dan bar analytics),
// jadi ia bukan sekadar metadata. Domain khatam sudah mewajibkannya dan menolak
// 400 bila kosong; domain grup belum, dan endpoint ini masih menerima klien yang
// tidak mengirimnya. Untuk sekarang nilai kosong jatuh ke waktu sekarang agar
// perilaku klien tidak berubah, TETAPI dicatat dengan level Warn: ia bukti bahwa
// seorang klien belum mengirim timestamp, sekaligus sinyal untuk memperketatnya
// menjadi 400 setelah klien dipastikan mengirim. Tanpa catatan ini, sesi bisa
// tercatat di hari yang salah tanpa jejak apa pun.
func (h *Handler) resolveStartedAt(r *http.Request, raw string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		fallback := time.Now().UTC()
		h.logger.WarnContext(r.Context(), "group session missing startedAt, defaulting to now",
			"group_id", chi.URLParam(r, "groupId"),
			"defaulted_to", fallback.Format(time.RFC3339),
		)

		return fallback, nil
	}

	parsed, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return time.Time{}, apperror.WithMessage(apperror.ErrInvalidRequest, "startedAt must be an RFC3339 timestamp")
	}

	return parsed, nil
}
