package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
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

// userID mengambil pemanggil dari konteks, atau menulis 401 dan mengembalikan
// false bila tidak ada. Nilainya di-trim: nilai yang hanya berisi spasi tak
// boleh lolos sebagai principal yang sah. Semua endpoint khatam butuh Auth,
// jadi pola ini berulang di setiap handler; satu helper menjaga semuanya sama.
func (h *Handler) userID(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return "", false
	}

	return userID, true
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
	ReadingSource string                  `json:"readingSource"`
	RequestID     *string                 `json:"requestId"`
}

type completeScheduleRequest struct {
	EndPosition   entity.ReadingPosition        `json:"endPosition"`
	EndedAt       string                        `json:"endedAt"`
	Duration      int                           `json:"durationSeconds"`
	ReadingSource string                        `json:"readingSource"`
	RequestID     *string                       `json:"requestId"`
	Reflection    *entity.CreateReflectionInput `json:"reflection"`
}

type regenerateRequest struct {
	TargetDate string                     `json:"targetDate"`
	Operation  entity.RegenerateOperation `json:"operation"`
}

type pauseRequest struct {
	EndDate    string  `json:"endDate"`
	ReasonCode *string `json:"reasonCode"`
	ReasonNote *string `json:"reasonNote"`
	RequestID  *string `json:"requestId"`
}

type resumeRequest struct {
	RequestID *string `json:"requestId"`
}

func (h *Handler) CreatePlan(w http.ResponseWriter, r *http.Request) {
	var request createPlanRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var startDate time.Time
	if strings.TrimSpace(request.StartDate) == "" {
		startDate = timeutil.Today(r.Context())
	} else {
		parsed, err := timeutil.ParseDate(request.StartDate)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate must be YYYY-MM-DD"), r.Context())
			return
		}
		startDate = parsed
	}

	targetDate, err := timeutil.ParseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"), r.Context())
		return
	}

	if request.StartSource == "" {
		request.StartSource = entity.StartSourceManual
	}

	plan, schedules, celebration, err := h.khatam.CreatePlan(r.Context(), usecase.CreatePlanInput{
		UserID:        userID,
		Name:          request.Name,
		StartDate:     startDate,
		TargetDate:    targetDate,
		StartPosition: request.StartPosition,
		StartSource:   request.StartSource,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	// notification is the server-authored first-plan text, or null when this was
	// not the reader's first plan. The app shows it locally; it never composes
	// the wording itself.
	httpresponse.Respond(w, http.StatusCreated, map[string]any{
		"plan":         plan,
		"schedules":    schedules,
		"notification": celebration,
	}, nil, r.Context())
}

func (h *Handler) ListArchives(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	if status := r.URL.Query().Get("status"); status != "completed" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "status must be completed"), r.Context())
		return
	}

	params := pagination.FromRequest(r)
	if rawPage := r.URL.Query().Get("page"); rawPage != "" {
		parsed, err := strconv.Atoi(rawPage)
		if err != nil || parsed < 1 {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "page must be a positive integer"), r.Context())
			return
		}
	}
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		parsed, err := strconv.Atoi(rawLimit)
		if err != nil || parsed < 1 {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "limit must be a positive integer"), r.Context())
			return
		}
	}

	archives, meta, err := h.khatam.ListArchives(r.Context(), userID, params)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Paginated(w, http.StatusOK, archives, meta)
}

func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	archive, err := h.khatam.Archive(r.Context(), userID, strings.TrimSpace(chi.URLParam(r, "id")))
	httpresponse.Respond(w, http.StatusOK, archive, err, r.Context())
}

func (h *Handler) ExportArchives(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	content, err := h.khatam.ExportArchives(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="qurafy-khatam-archive.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func (h *Handler) ArchiveShareSummary(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	summary, err := h.khatam.ArchiveShareSummary(r.Context(), userID, strings.TrimSpace(chi.URLParam(r, "id")))
	httpresponse.Respond(w, http.StatusOK, summary, err, r.Context())
}

func (h *Handler) ActivePlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	plan, err := h.khatam.ActivePlan(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, plan, err, r.Context())
}

func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	plan, err := h.khatam.Detail(r.Context(), planID, userID)
	httpresponse.Respond(w, http.StatusOK, plan, err, r.Context())
}

func (h *Handler) Schedules(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	status := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("status")))
	from := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("from")))
	params := pagination.FromRequest(r)
	schedules, meta, err := h.khatam.Schedules(r.Context(), planID, userID, params, status, from)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Paginated(w, http.StatusOK, schedules, meta)
}

func (h *Handler) Today(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	schedule, err := h.khatam.TodaySchedule(r.Context(), userID)
	httpresponse.Respond(w, http.StatusOK, schedule, err, r.Context())
}

func (h *Handler) CreateSession(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request createSessionRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	startedAt, err := timeutil.ParseDateTime(request.StartedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startedAt must be RFC3339"), r.Context())
		return
	}

	var endedAt *time.Time
	if strings.TrimSpace(request.EndedAt) != "" {
		value, err := timeutil.ParseDateTime(request.EndedAt)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"), r.Context())
			return
		}
		endedAt = &value
	}

	result, err := h.khatam.CreateSession(r.Context(), usecase.CreateSessionInput{
		ScheduleID:      scheduleID,
		UserID:          userID,
		StartPosition:   request.StartPosition,
		EndPosition:     request.EndPosition,
		StartedAt:       startedAt,
		EndedAt:         endedAt,
		DurationSeconds: request.Duration,
		ReadingSource:   request.ReadingSource,
		RequestID:       request.RequestID,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusCreated, result, nil, r.Context())
}

func (h *Handler) Sessions(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	history, err := h.khatam.GetSessionHistory(r.Context(), scheduleID, userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, history, nil, r.Context())
}

func (h *Handler) ScheduleShareSummary(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	summary, err := h.khatam.ScheduleShareSummary(r.Context(), scheduleID, userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, summary, nil, r.Context())
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request completeScheduleRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	endedAt, err := timeutil.ParseDateTime(request.EndedAt)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "endedAt must be RFC3339"), r.Context())
		return
	}

	result, err := h.khatam.CompleteSchedule(r.Context(), usecase.CompleteScheduleInput{
		ScheduleID:      scheduleID,
		UserID:          userID,
		EndPosition:     request.EndPosition,
		EndedAt:         endedAt,
		DurationSeconds: request.Duration,
		ReadingSource:   request.ReadingSource,
		RequestID:       request.RequestID,
		Reflection:      request.Reflection,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, result, nil, r.Context())
}

func (h *Handler) Regenerate(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request regenerateRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	targetDate, err := timeutil.ParseDate(request.TargetDate)
	if err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "targetDate must be YYYY-MM-DD"), r.Context())
		return
	}

	if !entity.IsValidRegenerateOperation(request.Operation) {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "operation must be smart_recovery or target_change"), r.Context())
		return
	}

	plan, schedules, err := h.khatam.Regenerate(r.Context(), planID, userID, targetDate, request.Operation)
	httpresponse.Respond(w, http.StatusOK, map[string]any{
		"plan":      plan,
		"schedules": schedules,
	}, err, r.Context())
}

// Pause jumps the plan until endDate. The plan stays active, past rows are
// untouched, and the target date moves only on resume.
func (h *Handler) Pause(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request pauseRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	if strings.TrimSpace(request.EndDate) == "" {
		httpresponse.AppError(w, apperror.New("PAUSE_END_DATE_REQUIRED", "endDate is required", 400), r.Context())
		return
	}

	endDate, err := timeutil.ParseDate(request.EndDate)
	if err != nil {
		httpresponse.AppError(w, apperror.New("PAUSE_END_DATE_REQUIRED", "endDate must be YYYY-MM-DD", 400), r.Context())
		return
	}

	result, err := h.khatam.Pause(r.Context(), usecase.PauseInput{
		PlanID:     planID,
		UserID:     userID,
		EndDate:    endDate,
		ReasonCode: parsePauseReason(request.ReasonCode),
		ReasonNote: request.ReasonNote,
		RequestID:  resolveOptional(request.RequestID),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, result, nil, r.Context())
}

// Resume ends the pause, shifts the target date by the days actually paused, and
// rebuilds the schedule from the last recorded reading position.
type excludedRangeRequest struct {
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
}

// AddExcludedRange marks a date window the plan does not owe (e.g. a menstrual
// period). The response is the refreshed plan overview.
func (h *Handler) AddExcludedRange(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request excludedRangeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	startDate, startErr := timeutil.ParseDate(request.StartDate)
	endDate, endErr := timeutil.ParseDate(request.EndDate)
	if startErr != nil || endErr != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "startDate and endDate must be YYYY-MM-DD"), r.Context())
		return
	}

	overview, err := h.khatam.AddExcludedRange(r.Context(), usecase.AddExcludedRangeInput{
		PlanID:    planID,
		UserID:    userID,
		StartDate: startDate,
		EndDate:   endDate,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, overview, nil, r.Context())
}

// RemoveExcludedRange drops one excluded window and returns the refreshed
// plan overview.
func (h *Handler) RemoveExcludedRange(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	rangeID := strings.TrimSpace(chi.URLParam(r, "excludedId"))
	if planID == "" || rangeID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id and excluded range id are required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	overview, err := h.khatam.RemoveExcludedRange(r.Context(), planID, rangeID, userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, overview, nil, r.Context())
}

func (h *Handler) Resume(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	var request resumeRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil && !errors.Is(err, io.EOF) {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	result, err := h.khatam.Resume(r.Context(), planID, userID, resolveOptional(request.RequestID))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, result, nil, r.Context())
}

func resolveOptional(value *string) string {
	if value == nil {
		return ""
	}

	return strings.TrimSpace(*value)
}

// parsePauseReason keeps an empty reason empty and passes anything else through,
// so the usecase owns the list of accepted codes.
func parsePauseReason(value *string) *entity.PauseReason {
	if value == nil {
		return nil
	}

	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}

	reason := entity.PauseReason(trimmed)

	return &reason
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	err := h.khatam.Cancel(r.Context(), planID, userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success cancel the plan")
}

func (h *Handler) Overview(w http.ResponseWriter, r *http.Request) {
	planID := strings.TrimSpace(chi.URLParam(r, "id"))
	if planID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "plan id is required"), r.Context())
		return
	}

	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	overview, err := h.khatam.Overview(r.Context(), planID, userID)
	httpresponse.Respond(w, http.StatusOK, overview, err, r.Context())
}
