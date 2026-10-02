package handler

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	appmiddleware "qurafy-services/internal/middleware"
	subscriptionUsecase "qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	subscriptions *subscriptionUsecase.Service
}

func New(subscriptions *subscriptionUsecase.Service) *Handler {
	return &Handler{subscriptions: subscriptions}
}

func (h *Handler) Entitlements(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized)
		return
	}

	view, err := h.subscriptions.GetEntitlements(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Respond(w, http.StatusOK, view, nil)
}

// webhookRequest is the provider-neutral envelope every store adapter normalises
// into before it reaches the service. The store-specific signature check happens
// in the provider adapter, ahead of this handler.
type webhookRequest struct {
	EventID   string          `json:"eventId"`
	EventType string          `json:"eventType"`
	Payload   json.RawMessage `json:"payload"`
}

func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	provider := strings.TrimSpace(chi.URLParam(r, "provider"))
	if provider == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "provider is required"))
		return
	}

	var request webhookRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	if strings.TrimSpace(request.EventID) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventId is required"))
		return
	}

	if strings.TrimSpace(request.EventType) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventType is required"))
		return
	}

	if request.Payload == nil {
		request.Payload = json.RawMessage(`{}`)
	}

	err := h.subscriptions.ProcessWebhookEvent(r.Context(), provider, request.EventID, request.EventType, request.Payload)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.JSON(w, http.StatusOK, httpresponse.Response{
		Code:    "200",
		Message: "success",
	})
}
