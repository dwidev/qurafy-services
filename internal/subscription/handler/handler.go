package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/subscription/iap"
	subscriptionUsecase "qurafy-services/internal/subscription/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	subscriptions *subscriptionUsecase.Service
	verifier      iap.Verifier
	logger        *slog.Logger
}

func New(subscriptions *subscriptionUsecase.Service, verifier iap.Verifier, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}

	return &Handler{subscriptions: subscriptions, verifier: verifier, logger: logger}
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

// webhookRequest is the provider-neutral envelope every store adapter
// normalises into before it reaches the service. The raw body is verified
// against the provider's signature before this envelope is decoded.
type webhookRequest struct {
	EventID   string          `json:"eventId"`
	EventType string          `json:"eventType"`
	Payload   json.RawMessage `json:"payload"`
}

// requestLogger returns a logger carrying the request id, so a webhook
// rejection can be traced back to one request in the access log. It never
// carries the signature or the body: both can hold store secrets or personal
// data.
func (h *Handler) requestLogger(r *http.Request) *slog.Logger {
	return h.logger.With("request_id", chimiddleware.GetReqID(r.Context()))
}

func (h *Handler) Webhook(w http.ResponseWriter, r *http.Request) {
	logger := h.requestLogger(r)

	provider := strings.TrimSpace(chi.URLParam(r, "provider"))
	if provider == "" {
		logger.WarnContext(r.Context(), "subscription webhook rejected: provider is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "provider is required"))
		return
	}

	logger = logger.With("provider", provider)

	// The signature covers the exact bytes, so the body is read once, verified,
	// then decoded from those same bytes. Re-reading r.Body after a JSON decode
	// would hand the verifier a body that no longer matches the signature.
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		logger.WarnContext(r.Context(), "subscription webhook rejected: could not read request body", "error", err)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "could not read request body"))
		return
	}

	if h.verifier == nil {
		logger.ErrorContext(r.Context(), "subscription webhook rejected: verifier is not configured")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInternal, "subscription verifier is not configured"))
		return
	}

	if err := h.verifier.Verify(provider, r, body); err != nil {
		// An unconfigured provider is a deployment gap the operator must fix,
		// so it is logged at error level. A bad signature is a rejected caller,
		// which is a warning. Neither log line includes the presented signature.
		if errors.Is(err, iap.ErrUnconfigured) {
			logger.ErrorContext(r.Context(), "subscription webhook rejected: provider is not configured")
		} else {
			logger.WarnContext(r.Context(), "subscription webhook rejected: signature is invalid")
		}

		httpresponse.AppError(w, signatureError(err))
		return
	}

	var request webhookRequest
	if err := json.Unmarshal(body, &request); err != nil {
		logger.WarnContext(r.Context(), "subscription webhook rejected: body is not valid JSON", "error", err)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"))
		return
	}

	if strings.TrimSpace(request.EventID) == "" {
		logger.WarnContext(r.Context(), "subscription webhook rejected: eventId is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventId is required"))
		return
	}

	logger = logger.With("event_id", request.EventID, "event_type", request.EventType)

	if strings.TrimSpace(request.EventType) == "" {
		logger.WarnContext(r.Context(), "subscription webhook rejected: eventType is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventType is required"))
		return
	}

	if request.Payload == nil {
		request.Payload = json.RawMessage(`{}`)
	}

	if err := h.subscriptions.ProcessWebhookEvent(r.Context(), provider, request.EventID, request.EventType, request.Payload); err != nil {
		// The access log already records the 4xx/5xx status; this line says why,
		// which is the part a status code cannot carry.
		logger.ErrorContext(r.Context(), "subscription webhook failed to process", "error", err)
		httpresponse.AppError(w, err)
		return
	}

	logger.InfoContext(r.Context(), "subscription webhook processed")
	httpresponse.JSON(w, http.StatusOK, httpresponse.Response{
		Code:    "200",
		Message: "success",
	})
}

// signatureError maps a verifier failure to the client-facing error. An
// unconfigured provider is a server misconfiguration (503), not a bad request:
// the caller did nothing wrong, the deployment is incomplete.
func signatureError(err error) *apperror.Error {
	if errors.Is(err, iap.ErrUnconfigured) {
		return apperror.WithMessage(apperror.ErrInvalidRequest, "this purchase provider is not enabled")
	}

	return apperror.ErrSignatureInvalid
}

// grantRequest is the operator-facing body for granting Pro without a store
// receipt. durationDays is optional: omit it for a grant with no expiry.
type grantRequest struct {
	UserID       string `json:"userId"`
	DurationDays *int   `json:"durationDays"`
	Reason       string `json:"reason"`
}

// GrantPro grants Qurafy Pro to a reader by hand.
//
// The route sits behind the operator basic-auth guard, not the reader JWT: it
// is an internal tool for beta testers and founding members while the store
// integrations are not live, and it must not be reachable by a normal client
// token even if one is compromised.
func (h *Handler) GrantPro(w http.ResponseWriter, r *http.Request) {
	logger := h.requestLogger(r)

	var request grantRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&request); err != nil {
		logger.WarnContext(r.Context(), "subscription grant rejected: body is not valid JSON", "error", err)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrSubscriptionGrantInvalid, "invalid JSON body"))
		return
	}

	if strings.TrimSpace(request.UserID) == "" {
		logger.WarnContext(r.Context(), "subscription grant rejected: userId is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrSubscriptionGrantInvalid, "userId is required"))
		return
	}

	if request.DurationDays != nil && *request.DurationDays <= 0 {
		logger.WarnContext(r.Context(), "subscription grant rejected: durationDays is not positive", "user_id", request.UserID)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrSubscriptionGrantInvalid, "durationDays must be greater than zero"))
		return
	}

	var duration *time.Duration
	if request.DurationDays != nil {
		value := time.Duration(*request.DurationDays) * 24 * time.Hour
		duration = &value
	}

	subscription, err := h.subscriptions.GrantPro(r.Context(), subscriptionUsecase.GrantRequest{
		UserID:   request.UserID,
		Duration: duration,
		Reason:   request.Reason,
	})
	if err != nil {
		logger.ErrorContext(r.Context(), "subscription grant failed", "user_id", request.UserID, "error", err)
		httpresponse.AppError(w, err)
		return
	}

	// Granted Pro is a privileged action, so it is logged at info level as an
	// audit trail. The reason is operator-supplied and is never logged, because
	// it can name a person or a private arrangement.
	logger.InfoContext(r.Context(), "subscription granted",
		"user_id", subscription.UserID,
		"provider", string(subscription.Provider),
		"expires_at", subscription.ExpiresAt,
	)

	httpresponse.Respond(w, http.StatusOK, map[string]any{
		"userId":    subscription.UserID,
		"tier":      string(subscription.Tier),
		"status":    string(subscription.Status),
		"provider":  string(subscription.Provider),
		"expiresAt": subscription.ExpiresAt,
	}, nil)
}
