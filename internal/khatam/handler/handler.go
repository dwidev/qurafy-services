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
	"qurafy-services/pkg/timeutil"
)

type Handler struct {
	khatam *usecase.Service
}

func New(khatam *usecase.Service) *Handler {
	return &Handler{khatam: khatam}
}

type createPlanRequest struct {
	Name          *string                `json:"name"`
	StartDate     string                 `json:"startDate"`
	TargetDate    string                 `json:"targetDate"`
	StartPosition entity.ReadingPosition `json:"startPosition"`
	StartSource   entity.StartSource     `json:"startSource"`
}

type createSessionRequest struct {
	StartPosition entity.ReadingPosition  `json:"startPosition"`
	EndPosition   *entity.ReadingPosition `json:"endPosition"`
	StartedAt     string                  `json:"startedAt"`
	EndedAt       string                  `json:"endedAt"`
	Duration      *int                    `json:"durationSeconds"`
	RequestID     *string                 `json:"requestId"`
}

type completeScheduleRequest struct {
	EndPosition entity.ReadingPosition        `json:"endPosition"`
	EndedAt     string                        `json:"endedAt"`
	Duration    int                           `json:"durationSeconds"`
	RequestID   *string                       `json:"requestId"`
	Reflection  *entity.CreateReflectionInput `json:"reflection"`
}

type regenerateRequest struct {
	TargetDate string `json:"targetDate"`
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

	var startDate time.Time
	if strings.TrimSpace(request.StartDate) == "" {
		startDate = timeutil.Today(r.Context())
	} else {
		parsed, err := timeutil.ParseDate(request.StartDate)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD"))
			return
		}
		startDate = parsed
	}

	targetDate, err := timeutil.ParseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"))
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

	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	params := pagination.FromRequest(r)
	schedules, meta, err := h.khatam.Schedules(r.Context(), planID, params, status)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Paginated(w, http.StatusOK, schedules, meta)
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

	startedAt, err := timeutil.ParseDateTime(request.StartedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedAt must be RFC3339"))
		return
	}

	var endedAt *time.Time
	if strings.TrimSpace(request.EndedAt) != "" {
		value, err := timeutil.ParseDateTime(request.EndedAt)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"))
			return
		}
		endedAt = &value
	}

	result, err := h.khatam.CreateSession(r.Context(), usecase.CreateSessionInput{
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

	httpresponse.Respond(w, http.StatusCreated, result, nil)
}

func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"))
		return
	}

	history, err := h.khatam.GetSessionHistory(r.Context(), scheduleID)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Respond(w, http.StatusOK, history, nil)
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

	endedAt, err := timeutil.ParseDateTime(request.EndedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"))
		return
	}

	result, err := h.khatam.CompleteSchedule(r.Context(), usecase.CompleteScheduleInput{
		ScheduleID:      scheduleID,
		EndPosition:     request.EndPosition,
		EndedAt:         endedAt,
		DurationSeconds: request.Duration,
		RequestID:       request.RequestID,
		Reflection:      request.Reflection,
	})
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.JSON(w, http.StatusOK, httpresponse.Response{
		Code:    "200",
		Message: "Success complete reading schedule",
		Data:    result,
	})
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

	targetDate, err := timeutil.ParseDate(request.TargetDate)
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
