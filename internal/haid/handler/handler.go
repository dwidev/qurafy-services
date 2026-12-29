package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/haid/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/timeutil"
)

type Handler struct {
	haid *usecase.Service
}

func New(haid *usecase.Service) *Handler {
	return &Handler{haid: haid}
}

func (h *Handler) userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return "", false
	}
	return userID, true
}

type createRequest struct {
	StartedOn string  `json:"startedOn"`
	EndedOn   *string `json:"endedOn"`
	Note      *string `json:"note"`
}

// List returns the reader's cycles and prediction summary.
func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	view, err := h.haid.List(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, view, err, r.Context())
}

// Summary returns only the prediction summary.
func (h *Handler) Summary(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	summary, err := h.haid.Summary(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, summary, err, r.Context())
}

// Create records a period start (or a completed historical cycle). Starting a
// period never shifts the khatam plan; the plan pauses while the period is open.
func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request createRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	startedOn, err := timeutil.ParseDate(strings.TrimSpace(request.StartedOn))
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedOn must be YYYY-MM-DD"), r.Context())
		return
	}

	var endedOn *time.Time
	if request.EndedOn != nil && strings.TrimSpace(*request.EndedOn) != "" {
		parsed, parseErr := timeutil.ParseDate(strings.TrimSpace(*request.EndedOn))
		if parseErr != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedOn must be YYYY-MM-DD"), r.Context())
			return
		}
		endedOn = &parsed
	}

	period, err := h.haid.Create(r.Context(), usecase.CreateInput{
		UserID:    userID,
		StartedOn: startedOn,
		EndedOn:   endedOn,
		Note:      request.Note,
	})
	httpresponse.Respond(w, http.StatusCreated, period, err, r.Context())
}

type updateRequest struct {
	StartedOn  *string         `json:"startedOn"`
	EndedOn    json.RawMessage `json:"endedOn"`
	Note       json.RawMessage `json:"note"`
	PlanChoice *string         `json:"planChoice"`
	ResumeOn   *string         `json:"resumeOn"`
}

// Update edits a cycle; endedOn null reopens it, endedOn date finishes it and
// requires planChoice keep|shift (and optional resumeOn today|tomorrow, default
// tomorrow) for the active khatam plan.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "period id is required"), r.Context())
		return
	}

	var request updateRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	input := usecase.UpdateInput{UserID: userID, ID: id, PlanChoice: request.PlanChoice, ResumeOn: request.ResumeOn}

	if request.StartedOn != nil {
		parsed, parseErr := timeutil.ParseDate(strings.TrimSpace(*request.StartedOn))
		if parseErr != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedOn must be YYYY-MM-DD"), r.Context())
			return
		}
		input.StartedOn = &parsed
	}

	if request.EndedOn != nil {
		input.EndedOnSet = true
		if string(request.EndedOn) != "null" {
			var raw string
			if err := json.Unmarshal(request.EndedOn, &raw); err != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedOn must be YYYY-MM-DD or null"), r.Context())
				return
			}
			parsed, parseErr := timeutil.ParseDate(strings.TrimSpace(raw))
			if parseErr != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedOn must be YYYY-MM-DD or null"), r.Context())
				return
			}
			input.EndedOn = &parsed
		}
	}

	if request.Note != nil {
		input.NoteSet = true
		if string(request.Note) != "null" {
			var raw string
			if err := json.Unmarshal(request.Note, &raw); err != nil {
				httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "note must be a string or null"), r.Context())
				return
			}
			input.Note = &raw
		}
	}

	period, err := h.haid.Update(r.Context(), input)
	httpresponse.Respond(w, http.StatusOK, period, err, r.Context())
}

// Delete removes a cycle.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if id == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "period id is required"), r.Context())
		return
	}

	if err := h.haid.Delete(r.Context(), id, userID); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, nil, nil, r.Context())
}
