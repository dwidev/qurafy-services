package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/reminder/entity"
	"qurafy-services/internal/reminder/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/quiethours"
)

// Handler exposes the reminder endpoints. It stays thin: parse, validate the
// shape, call the usecase, format. All rules live in the usecase.
type Handler struct {
	reminders *usecase.Service
}

func New(reminders *usecase.Service) *Handler {
	return &Handler{reminders: reminders}
}

type quietHoursResponse struct {
	Enabled      bool   `json:"enabled"`
	StartMinutes int    `json:"startMinutes"`
	EndMinutes   int    `json:"endMinutes"`
	StartTime    string `json:"startTime"`
	EndTime      string `json:"endTime"`
}

type reminderKindResponse struct {
	Kind            string  `json:"kind"`
	IsActive        bool    `json:"isActive"`
	RequiresPro     bool    `json:"requiresPro"`
	AvailableInTier bool    `json:"availableInTier"`
	NextSendAt      *string `json:"nextSendAt"`
}

type remindersResponse struct {
	OfferAvailable         bool                   `json:"offerAvailable"`
	Tier                   string                 `json:"tier"`
	MaxPerDay              int                    `json:"maxPerDay"`
	Timezone               string                 `json:"timezone"`
	SendHour               int                    `json:"sendHour"`
	SendHourIsCustom       bool                   `json:"sendHourIsCustom"`
	BehindSendHour         int                    `json:"behindSendHour"`
	BehindSendHourIsCustom bool                   `json:"behindSendHourIsCustom"`
	EffectiveSendTime      string                 `json:"effectiveSendTime"`
	Shifted                bool                   `json:"shifted"`
	QuietHours             quietHoursResponse     `json:"quietHours"`
	Kinds                  []reminderKindResponse `json:"kinds"`
}

type quietHoursRequest struct {
	Enabled      *bool `json:"enabled"`
	StartMinutes *int  `json:"startMinutes"`
	EndMinutes   *int  `json:"endMinutes"`
}

type updateRemindersRequest struct {
	SendHour       *int               `json:"sendHour"`
	BehindSendHour *int               `json:"behindSendHour"`
	Timezone       *string            `json:"timezone"`
	QuietHours     *quietHoursRequest `json:"quietHours"`
	Kinds          map[string]bool    `json:"kinds"`
}

type disableRequest struct {
	Kind *string `json:"kind"`
}

type registerDeviceRequest struct {
	Token    string  `json:"token"`
	Platform string  `json:"platform"`
	DeviceID *string `json:"deviceId"`
}

type unregisterDeviceRequest struct {
	Token string `json:"token"`
}

type recordOpenRequest struct {
	OpenedAt *string `json:"openedAt"`
	Source   *string `json:"source"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	view, err := h.reminders.GetReminders(r.Context(), userID, r.Header.Get("X-Timezone"))
	httpresponse.Respond(w, http.StatusOK, toResponse(view), err, r.Context())
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request updateRemindersRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	view, err := h.reminders.UpdateReminders(r.Context(), usecase.UpdateRemindersInput{
		UserID:         userID,
		TimezoneHeader: r.Header.Get("X-Timezone"),
		SendHour:       request.SendHour,
		BehindSendHour: request.BehindSendHour,
		Timezone:       request.Timezone,
		QuietHours:     toQuietHoursInput(request.QuietHours),
		Kinds:          request.Kinds,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, toResponse(view), nil, r.Context())
}

// Disable answers the one-step action inside the notification (BR-REM-6), so an
// empty body is valid and means "switch everything off".
func (h *Handler) Disable(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request disableRequest
	if err := decodeOptionalBody(r, &request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	if err := h.reminders.DisableReminders(r.Context(), userID, request.Kind); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success disable reminders")
}

func (h *Handler) RegisterDevice(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request registerDeviceRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	if err := h.reminders.RegisterDevice(
		r.Context(),
		userID,
		request.Token,
		request.Platform,
		request.DeviceID,
	); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success register device")
}

// UnregisterDevice takes the token on the body rather than the query string, so
// it never lands in an access log.
func (h *Handler) UnregisterDevice(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request unregisterDeviceRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	if err := h.reminders.UnregisterDevice(r.Context(), userID, request.Token); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Success unregister device")
}

// RecordOpen answers 204 whether or not anything changed, and never 404: the
// app has no use for the difference, and reporting it would let the endpoint be
// used to probe for reminder ids.
func (h *Handler) RecordOpen(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request recordOpenRequest
	if err := decodeOptionalBody(r, &request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	at := time.Now().UTC()

	if request.OpenedAt != nil && strings.TrimSpace(*request.OpenedAt) != "" {
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(*request.OpenedAt))
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(
				apperror.ErrInvalidRequest,
				"openedAt must be an RFC3339 timestamp",
			), r.Context())
			return
		}

		at = parsed.UTC()
	}

	source := entity.OpenSourcePushTap

	if request.Source != nil && strings.TrimSpace(*request.Source) != "" {
		if !entity.IsValidOpenSource(*request.Source) {
			httpresponse.AppError(w, apperror.WithMessage(
				apperror.ErrInvalidRequest,
				"source must be one of push_tap, app_open",
			), r.Context())
			return
		}

		source = entity.OpenSource(*request.Source)
	}

	if _, err := h.reminders.RecordOpen(r.Context(), idParam(r), userID, at, source); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}

func authenticatedUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	userID := appmiddleware.UserID(r.Context())

	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return "", false
	}

	return userID, true
}

func idParam(r *http.Request) string {
	return strings.TrimSpace(chi.URLParam(r, "id"))
}

func decodeOptionalBody(r *http.Request, target any) error {
	if r.Body == nil {
		return nil
	}

	if err := json.NewDecoder(r.Body).Decode(target); err != nil && err != io.EOF {
		return err
	}

	return nil
}

func toQuietHoursInput(request *quietHoursRequest) *usecase.QuietHoursInput {
	if request == nil {
		return nil
	}

	return &usecase.QuietHoursInput{
		Enabled:      request.Enabled,
		StartMinutes: request.StartMinutes,
		EndMinutes:   request.EndMinutes,
	}
}

func toResponse(view usecase.RemindersView) remindersResponse {
	kinds := make([]reminderKindResponse, 0, len(view.Kinds))

	for _, kind := range view.Kinds {
		var nextSendAt *string

		if kind.NextSendAt != nil {
			value := kind.NextSendAt.UTC().Format(time.RFC3339)
			nextSendAt = &value
		}

		kinds = append(kinds, reminderKindResponse{
			Kind:            string(kind.Kind),
			IsActive:        kind.IsActive,
			RequiresPro:     kind.RequiresPro,
			AvailableInTier: kind.AvailableInTier,
			NextSendAt:      nextSendAt,
		})
	}

	return remindersResponse{
		OfferAvailable:         view.OfferAvailable,
		Tier:                   string(view.Tier),
		MaxPerDay:              view.MaxPerDay,
		Timezone:               view.Timezone,
		SendHour:               view.SendHour,
		SendHourIsCustom:       view.SendHourIsCustom,
		BehindSendHour:         view.BehindSendHour,
		BehindSendHourIsCustom: view.BehindSendHourIsCustom,
		EffectiveSendTime:      view.EffectiveSendTime,
		Shifted:                view.Shifted,
		QuietHours: quietHoursResponse{
			Enabled:      view.QuietHours.Enabled,
			StartMinutes: view.QuietHours.StartMinutes,
			EndMinutes:   view.QuietHours.EndMinutes,
			StartTime:    quiethours.FormatMinuteOfDay(view.QuietHours.StartMinutes),
			EndTime:      quiethours.FormatMinuteOfDay(view.QuietHours.EndMinutes),
		},
		Kinds: kinds,
	}
}
