package handler

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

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
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	view, err := h.subscriptions.GetEntitlements(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, view, nil, r.Context())
}

// SubscriptionHistory serves the reader's billing timeline: the current
// subscription first, then the store events newest first. It exposes no amount,
// token, or order id.
func (h *Handler) SubscriptionHistory(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "limit must be a positive integer"), r.Context())
			return
		}
		limit = parsed
	}

	history, err := h.subscriptions.SubscriptionHistory(r.Context(), userID, limit)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, history, nil, r.Context())
}

// acknowledgeRequest names the badges the app has shown. Codes that are
// unknown, already acknowledged, or not the reader's own are ignored.
type acknowledgeRequest struct {
	Codes []string `json:"codes"`
}

// AcknowledgeEntitlements marks pending badges as seen so they stop appearing
// in newlyUnlocked. It is idempotent by design: a stale or unknown code must
// never make the app retry forever.
func (h *Handler) AcknowledgeEntitlements(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var request acknowledgeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	if err := h.subscriptions.AcknowledgeEntitlements(r.Context(), userID, request.Codes); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, nil, nil, r.Context())
}

// Plans serves the purchase catalogue. Prices are not included: the client reads
// the live price from the store SDK and only takes identity, features, and SKUs
// from here.
func (h *Handler) Plans(w http.ResponseWriter, r *http.Request) {
	plans := h.subscriptions.ListPlans()

	httpresponse.Respond(w, http.StatusOK, map[string]any{"plans": plans}, nil, r.Context())
}

// verifyRequest is the client's proof of purchase. The backend verifies it with
// the store before writing any entitlement, so this body is never trusted on its
// own.
type verifyRequest struct {
	Provider      string `json:"provider"`
	ProductID     string `json:"productId"`
	PurchaseToken string `json:"purchaseToken"`
	TransactionID string `json:"transactionId"`
}

// Verify checks a client purchase proof with the store and returns the reader's
// refreshed entitlement snapshot, so the client can update without a second
// round trip.
func (h *Handler) Verify(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var request verifyRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	view, err := h.subscriptions.VerifyPurchase(r.Context(), userID, subscriptionUsecase.VerifyPurchaseInput{
		Provider:      request.Provider,
		ProductID:     request.ProductID,
		PurchaseToken: request.PurchaseToken,
		TransactionID: request.TransactionID,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, view, nil, r.Context())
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
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "provider is required"), r.Context())
		return
	}

	logger = logger.With("provider", provider)

	// The signature covers the exact bytes, so the body is read once, verified,
	// then decoded from those same bytes. Re-reading r.Body after a JSON decode
	// would hand the verifier a body that no longer matches the signature.
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		logger.WarnContext(r.Context(), "subscription webhook rejected: could not read request body", "error", err)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "could not read request body"), r.Context())
		return
	}

	if h.verifier == nil {
		logger.ErrorContext(r.Context(), "subscription webhook rejected: verifier is not configured")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInternal, "subscription verifier is not configured"), r.Context())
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

		httpresponse.AppError(w, signatureError(err), r.Context())
		return
	}

	request, err := normalizeWebhook(provider, body)
	if err != nil {
		logger.WarnContext(r.Context(), "subscription webhook rejected: body could not be normalised", "error", err)
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid webhook body"), r.Context())
		return
	}

	if strings.TrimSpace(request.EventID) == "" {
		logger.WarnContext(r.Context(), "subscription webhook rejected: eventId is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventId is required"), r.Context())
		return
	}

	logger = logger.With("event_id", request.EventID, "event_type", request.EventType)

	if strings.TrimSpace(request.EventType) == "" {
		logger.WarnContext(r.Context(), "subscription webhook rejected: eventType is missing")
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "eventType is required"), r.Context())
		return
	}

	if request.Payload == nil {
		request.Payload = json.RawMessage(`{}`)
	}

	if err := h.subscriptions.ProcessWebhookEvent(r.Context(), provider, request.EventID, request.EventType, request.Payload); err != nil {
		// The access log already records the 4xx/5xx status; this line says why,
		// which is the part a status code cannot carry.
		logger.ErrorContext(r.Context(), "subscription webhook failed to process", "error", err)
		httpresponse.AppError(w, err, r.Context())
		return
	}

	// A notification we cannot act on is still a success: the app gets 200 so
	// Pub/Sub stops retrying. Log it at warn with the order id when there is
	// one, never the purchase token.
	if eventType := strings.ToLower(strings.TrimSpace(request.EventType)); eventType == "unknown" || eventType == "refund_review_pending" {
		warnLogger := logger
		if orderID := webhookOrderID(request.Payload); orderID != "" {
			warnLogger = warnLogger.With("order_id", orderID)
		}

		warnLogger.WarnContext(r.Context(), "subscription webhook recorded without entitlement change")
	}

	logger.InfoContext(r.Context(), "subscription webhook processed")
	httpresponse.Success(w, http.StatusOK, nil)
}

// webhookOrderID reads the order id from the normalised payload when it carries
// one at the top level. The purchase token is deliberately not read here: it
// must never reach the logs.
func webhookOrderID(payload json.RawMessage) string {
	var fields struct {
		OrderID string `json:"orderId"`
	}
	if err := json.Unmarshal(payload, &fields); err != nil {
		return ""
	}

	return strings.TrimSpace(fields.OrderID)
}

// normalizeWebhook folds a store's raw body into the provider-neutral envelope
// the service reads. It prefers the provider's own shape (Pub/Sub for Play,
// signedPayload for Apple) and falls back to the neutral envelope, which is
// what a dev adapter posts directly.
func normalizeWebhook(provider string, body []byte) (webhookRequest, error) {
	switch provider {
	case iap.ProviderPlayStore:
		notification, err := iap.NormalizePlayRTDN(body)
		if err == nil {
			return toWebhookRequest(notification), nil
		}
	case iap.ProviderAppStore:
		notification, err := iap.NormalizeAppleV2(body)
		if err == nil {
			return toWebhookRequest(notification), nil
		}
	}

	// Neutral envelope: either a dev adapter or a shape the provider normaliser
	// did not recognise.
	var request webhookRequest
	if err := json.Unmarshal(body, &request); err != nil {
		return webhookRequest{}, err
	}

	return request, nil
}

func toWebhookRequest(notification iap.NormalizedNotification) webhookRequest {
	return webhookRequest{
		EventID:   notification.EventID,
		EventType: notification.EventType,
		Payload:   json.RawMessage(notification.Payload),
	}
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
