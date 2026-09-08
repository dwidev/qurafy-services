package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/khatam/entity"
	"qurafy-services/internal/khatam/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/pagination"
)

type Handler struct {
	khatam *usecase.Service
}

func New(khatam *usecase.Service) *Handler {
	return &Handler{khatam: khatam}
}

type createPlanRequest struct {
	Name          *string                `json:"name"`
	StartDate     string                 `json:"start_date"`
	TargetDate    string                 `json:"target_date"`
	StartPosition entity.ReadingPosition `json:"start_position"`
	StartSource   entity.StartSource     `json:"start_source"`
}

type createSessionRequest struct {
	StartPosition entity.ReadingPosition  `json:"start_position"`
	EndPosition   *entity.ReadingPosition `json:"end_position"`
	StartedAt     string                  `json:"started_at"`
	EndedAt       string                  `json:"ended_at"`
	Duration      *int                    `json:"duration_seconds"`
	RequestID     *string                 `json:"request_id"`
}

type completeScheduleRequest struct {
	EndPosition entity.ReadingPosition `json:"end_position"`
	EndedAt     string                 `json:"ended_at"`
	Duration    int                    `json:"duration_seconds"`
	RequestID   *string                `json:"request_id"`
}

type regenerateRequest struct {
	TargetDate string `json:"target_date"`
}

func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var request createPlanRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	startDate, err := parseDate(request.StartDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD"))
		return
	}

	targetDate, err := parseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"))
		return
	}

	if request.StartPosition.Page <= 0 {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startPosition.page is required"))
		return
	}

	if request.StartSource == "" {
		request.StartSource = entity.StartSourceManual
	}

	plan, schedules, err := h.khatam.CreatePlan(r.Context(), usecase.CreatePlanInput{
		UserID:        userID,
		Name:          request.Name,
		StartDate:     startDate,
		TargetDate:    targetDate,
		StartPosition: request.StartPosition,
		StartSource:   request.StartSource,
	})
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Respond(w, http.StatusCreated, map[string]any{
		"plan":      plan,
		"schedules": schedules,
	}, nil)
}

func (h *Handler) ActivePlan(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	plan, err := h.khatam.ActivePlan(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, plan, err)
}

func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	plan, err := h.khatam.Detail(r.Context(), planID)
	httpresponse.Respond(w, http.StatusOK, plan, err)
}

func (h *Handler) Schedules(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	params := pagination.FromRequest(r)
	schedules, meta, err := h.khatam.Schedules(r.Context(), planID, params)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Success(w, http.StatusOK, pagination.NewPageResult(schedules, meta))
}

func (h *Handler) Today(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	schedule, err := h.khatam.TodaySchedule(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, schedule, err)
}

func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"))
		return
	}

	var request createSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	startedAt, err := parseDateTime(request.StartedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedAt must be RFC3339"))
		return
	}

	var endedAt *time.Time
	if strings.TrimSpace(request.EndedAt) != "" {
		value, err := parseDateTime(request.EndedAt)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"))
			return
		}
		endedAt = &value
	}

	_, err = h.khatam.CreateSession(r.Context(), usecase.CreateSessionInput{
		ScheduleID:      scheduleID,
		StartPosition:   request.StartPosition,
		EndPosition:     request.EndPosition,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationSeconds: request.Duration,
		RequestID:       request.RequestID,
	})
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Message(w, http.StatusCreated, "Success create reading session")
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"))
		return
	}

	var request completeScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	endedAt, err := parseDateTime(request.EndedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"))
		return
	}

	_, err = h.khatam.CompleteSchedule(r.Context(), usecase.CompleteScheduleInput{
		ScheduleID:      scheduleID,
		EndPosition:     request.EndPosition,
		EndedAt:         endedAt,
		DurationSeconds: request.Duration,
		RequestID:       request.RequestID,
	})
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success complete reading schedule")
}

func (h *Handler) Regenerate(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	var request regenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	targetDate, err := parseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"))
		return
	}

	plan, schedules, err := h.khatam.Regenerate(r.Context(), planID, targetDate)
	httpresponse.Respond(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"schedules": schedules,
	}, err)
}

func (h *Handler) UpdatePlan(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	var request struct {
		TargetDate string `json:"target_date"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	targetDate, err := parseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"))
		return
	}

	plan, schedules, err := h.khatam.UpdatePlan(r.Context(), usecase.UpdatePlanInput{
		PlanID:     planID,
		TargetDate: targetDate,
	})
	httpresponse.Respond(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"schedules": schedules,
	}, err)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	err := h.khatam.Cancel(r.Context(), planID)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success cancel the plan")
}

func parseDate(value string) (time.Time, error) {
	return time.Parse("2006-01-02", strings.TrimSpace(value))
}

func parseDateTime(value string) (time.Time, error) {
	return time.Parse(time.RFC3339, strings.TrimSpace(value))
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"))
		return
	}

	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	overview, err := h.khatam.Overview(r.Context(), planID, userID)
	httpresponse.Respond(w, http.StatusOK, overview, err)
}
