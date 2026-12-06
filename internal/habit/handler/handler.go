package handler

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/habit/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/timeutil"
)

type Handler struct {
	habits *usecase.Service
}

func New(habits *usecase.Service) *Handler {
	return &Handler{habits: habits}
}

type createHabitRequest struct {
	RequestID       string  `json:"requestId"`
	Title           string  `json:"title"`
	IconKey         string  `json:"iconKey"`
	Category        string  `json:"category"`
	Mode            string  `json:"mode"`
	ScheduleLabel   string  `json:"scheduleLabel"`
	Target          *int    `json:"target"`
	TargetUnit      string  `json:"targetUnit"`
	IsPinned        bool    `json:"isPinned"`
	Source          string  `json:"source"`
	StartDate       string  `json:"startDate"`
	ReminderEnabled bool    `json:"reminderEnabled"`
	ReminderTime    *string `json:"reminderTime"`
}

type updateHabitRequest struct {
	Title           *string        `json:"title"`
	IconKey         *string        `json:"iconKey"`
	Target          *int           `json:"target"`
	TargetUnit      *string        `json:"targetUnit"`
	IsPinned        *bool          `json:"isPinned"`
	Status          *string        `json:"status"`
	StartDate       *string        `json:"startDate"`
	ReminderEnabled *bool          `json:"reminderEnabled"`
	ReminderTime    nullableString `json:"reminderTime"`
}

// nullableString distinguishes an omitted field from an explicit JSON null.
type nullableString struct {
	Set   bool
	Value *string
}

func (n *nullableString) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		n.Value = nil
		return nil
	}

	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	n.Value = &value

	return nil
}

type setEntryRequest struct {
	Value int `json:"value"`
}

type setPrayerDoneRequest struct {
	Done bool `json:"done"`
}

func (h *Handler) Dashboard(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	from, err := optionalDate(r.URL.Query().Get("from"))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}
	to, err := optionalDate(r.URL.Query().Get("to"))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	out, err := h.habits.Dashboard(r.Context(), usecase.ListHabitsInput{
		UserID:   userID,
		Status:   r.URL.Query().Get("status"),
		From:     from,
		To:       to,
		Timezone: rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, out)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var req createHabitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	view, err := h.habits.CreateHabit(r.Context(), usecase.CreateHabitInput{
		UserID:          userID,
		RequestID:       req.RequestID,
		Title:           req.Title,
		IconKey:         req.IconKey,
		Category:        req.Category,
		Mode:            req.Mode,
		ScheduleLabel:   req.ScheduleLabel,
		Target:          req.Target,
		TargetUnit:      req.TargetUnit,
		IsPinned:        req.IsPinned,
		Source:          req.Source,
		StartDate:       req.StartDate,
		ReminderEnabled: req.ReminderEnabled,
		ReminderTime:    req.ReminderTime,
		Timezone:        rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusCreated, view)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "habit id is required"), r.Context())
		return
	}

	var req updateHabitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	view, err := h.habits.UpdateHabit(r.Context(), usecase.UpdateHabitInput{
		UserID:          userID,
		HabitID:         id,
		Title:           req.Title,
		IconKey:         req.IconKey,
		Target:          req.Target,
		TargetUnit:      req.TargetUnit,
		IsPinned:        req.IsPinned,
		Status:          req.Status,
		StartDate:       req.StartDate,
		ReminderEnabled: req.ReminderEnabled,
		ReminderTimeSet: req.ReminderTime.Set,
		ReminderTime:    req.ReminderTime.Value,
		Timezone:        rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, view)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	if err := h.habits.DeleteHabit(r.Context(), userID, chi.URLParam(r, "id")); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}

func (h *Handler) SetEntry(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var req setEntryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	out, err := h.habits.SetEntry(r.Context(), usecase.SetEntryInput{
		UserID:   userID,
		HabitID:  chi.URLParam(r, "id"),
		Date:     chi.URLParam(r, "date"),
		Value:    req.Value,
		Timezone: rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, out)
}

func (h *Handler) ListEntries(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	query := r.URL.Query()
	from, err := requiredDate(query.Get("from"))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}
	to, err := requiredDate(query.Get("to"))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	page, limit := paginationFromQuery(query.Get("page"), query.Get("limit"))

	out, err := h.habits.ListEntries(r.Context(), usecase.ListEntriesInput{
		UserID:  userID,
		HabitID: chi.URLParam(r, "id"),
		From:    from,
		To:      to,
		Page:    page,
		Limit:   limit,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Paginated(w, http.StatusOK, out.Items, out.Pagination)
}

func (h *Handler) ListPrayers(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	date, err := optionalDate(r.URL.Query().Get("date"))
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	out, err := h.habits.ListPrayers(r.Context(), usecase.ListPrayersInput{
		UserID:   userID,
		Date:     date,
		Timezone: rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, out)
}

func (h *Handler) SetPrayerDone(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var req setPrayerDoneRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	out, err := h.habits.SetPrayerDone(r.Context(), usecase.SetPrayerDoneInput{
		UserID:    userID,
		PrayerKey: chi.URLParam(r, "prayerKey"),
		Date:      chi.URLParam(r, "date"),
		Done:      req.Done,
		Timezone:  rawTimezone(r),
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, out)
}

// rawTimezone returns the client-supplied timezone header, or empty when absent.
// The usecase falls back to the user's stored timezone then Asia/Jakarta.
func rawTimezone(r *http.Request) string {
	timezone := strings.TrimSpace(r.Header.Get("X-Timezone"))
	if timezone == "" {
		timezone = strings.TrimSpace(r.Header.Get("Time-Zone"))
	}

	return timezone
}

func optionalDate(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}

	parsed, err := timeutil.ParseDate(raw)
	if err != nil {
		return nil, apperror.WithMessage(apperror.ErrInvalidRequest, "date must be YYYY-MM-DD")
	}

	return &parsed, nil
}

func requiredDate(raw string) (time.Time, error) {
	parsed, err := optionalDate(raw)
	if err != nil {
		return time.Time{}, err
	}
	if parsed == nil {
		return time.Time{}, apperror.WithMessage(apperror.ErrInvalidRequest, "from and to are required")
	}

	return *parsed, nil
}

func paginationFromQuery(pageRaw, limitRaw string) (int, int) {
	page, limit := 0, 0
	if value, err := parseInt(pageRaw); err == nil {
		page = value
	}
	if value, err := parseInt(limitRaw); err == nil {
		limit = value
	}

	return page, limit
}

func parseInt(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}

	value := 0
	for _, char := range raw {
		if char < '0' || char > '9' {
			return 0, apperror.ErrInvalidRequest
		}
		value = value*10 + int(char-'0')
	}

	return value, nil
}
