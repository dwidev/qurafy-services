package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"qurafy-services/internal/calendar/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/timeutil"
)

type Handler struct {
	calendar *usecase.Service
}

func New(calendar *usecase.Service) *Handler {
	return &Handler{calendar: calendar}
}

func (h *Handler) GetDay(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	loc := timeutil.LocationFromContext(r.Context())

	date := timeutil.TodayIn(loc)
	if dateStr := r.URL.Query().Get("date"); dateStr != "" {
		parsed, err := timeutil.ParseDate(dateStr)
		if err != nil {
			httpresponse.AppError(w, apperror.ErrInvalidDateRange, r.Context())
			return
		}
		date = parsed
	}

	data, err := h.calendar.Day(r.Context(), userID, date, loc)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil, r.Context())
}

func (h *Handler) GetCalendar(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	loc := timeutil.LocationFromContext(r.Context())
	q := r.URL.Query()

	var from, to time.Time

	if fromStr, toStr := q.Get("from"), q.Get("to"); fromStr != "" && toStr != "" {
		var err error
		from, err = timeutil.ParseDate(fromStr)
		if err != nil {
			httpresponse.AppError(w, apperror.ErrInvalidDateRange, r.Context())
			return
		}
		to, err = timeutil.ParseDate(toStr)
		if err != nil {
			httpresponse.AppError(w, apperror.ErrInvalidDateRange, r.Context())
			return
		}
	} else if monthStr := q.Get("month"); monthStr != "" {
		parsed, err := time.Parse("2006-01", monthStr)
		if err != nil {
			httpresponse.AppError(w, apperror.ErrInvalidDateRange, r.Context())
			return
		}
		from, to = timeutil.MonthRange(parsed.Year(), parsed.Month())
	} else {
		today := timeutil.TodayIn(loc)
		from, to = timeutil.MonthRange(today.Year(), today.Month())
	}

	data, err := h.calendar.Month(r.Context(), userID, from, to, loc)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil, r.Context())
}

func (h *Handler) GetWeek(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	loc := timeutil.LocationFromContext(r.Context())

	refDate := timeutil.TodayIn(loc)
	if dateStr := r.URL.Query().Get("date"); dateStr != "" {
		parsed, err := timeutil.ParseDate(dateStr)
		if err != nil {
			httpresponse.AppError(w, apperror.ErrInvalidDateRange, r.Context())
			return
		}
		refDate = parsed
	}

	weekOffset := 0
	if wStr := r.URL.Query().Get("weekOffset"); wStr != "" {
		parsed, err := strconv.Atoi(wStr)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidDateRange, "weekOffset must be a valid number"), r.Context())
			return
		}
		weekOffset = parsed
	}

	data, err := h.calendar.Week(r.Context(), userID, refDate, weekOffset, loc)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil, r.Context())
}
