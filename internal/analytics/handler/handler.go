package handler

import (
	"net/http"
	"strconv"
	"strings"

	"qurafy-services/internal/analytics/usecase"
	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	analytics *usecase.Service
}

func New(analytics *usecase.Service) *Handler {
	return &Handler{analytics: analytics}
}

func (h *Handler) GetAnalytics(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	month := 0
	if mStr := r.URL.Query().Get("month"); mStr != "" {
		if parsed, err := strconv.Atoi(mStr); err == nil {
			month = parsed
		}
	}

	year := 0
	if yStr := r.URL.Query().Get("year"); yStr != "" {
		if parsed, err := strconv.Atoi(yStr); err == nil {
			year = parsed
		}
	}

	days := 0
	if daysStr := r.URL.Query().Get("days"); daysStr != "" {
		if parsed, err := strconv.Atoi(daysStr); err == nil {
			days = parsed
		}
	}

	weekOffset := 0
	if wStr := r.URL.Query().Get("weekOffset"); wStr != "" {
		if parsed, err := strconv.Atoi(wStr); err == nil {
			weekOffset = parsed
		} else {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "weekOffset must be a valid number"))
			return
		}
	}

	recentLimit := 0
	if limitStr := r.URL.Query().Get("recentLimit"); limitStr != "" {
		if parsed, err := strconv.Atoi(limitStr); err == nil {
			recentLimit = parsed
		}
	}

	data, err := h.analytics.GetAnalytics(r.Context(), userID, usecase.AnalyticsParams{
		Month:       month,
		Year:        year,
		WeekOffset:  weekOffset,
		Days:        days,
		RecentLimit: recentLimit,
		Period:      r.URL.Query().Get("period"),
	})
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil)
}

func (h *Handler) GetYearlyAnalytics(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	year := 0
	if yStr := r.URL.Query().Get("year"); yStr != "" {
		if parsed, err := strconv.Atoi(yStr); err == nil {
			year = parsed
		} else {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "year must be a valid number"))
			return
		}
	}

	data, err := h.analytics.GetYearlyAnalytics(r.Context(), userID, year)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Respond(w, http.StatusOK, data, nil)
}
