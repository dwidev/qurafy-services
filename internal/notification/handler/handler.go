package handler

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/notification/entity"
	"qurafy-services/internal/notification/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/quiethours"
)

// Handler exposes the notification endpoints. It stays thin: parse, validate the
// shape, call the usecase, format. All rules live in the usecase.
type Handler struct {
	notifications *usecase.Service
	logger        *slog.Logger
}

func New(notifications *usecase.Service) *Handler {
	return &Handler{notifications: notifications, logger: slog.Default()}
}

// WithLogger swaps the logger used for best-effort side effects whose failure is
// deliberately not fatal, such as the lazy verse backfill. The default is the
// process logger, so a swallowed backfill is not silent.
func (h *Handler) WithLogger(logger *slog.Logger) *Handler {
	if logger != nil {
		h.logger = logger
	}

	return h
}

type itemResponse struct {
	ID        string            `json:"id"`
	Category  string            `json:"category"`
	Kind      string            `json:"kind"`
	Title     string            `json:"title"`
	Body      string            `json:"body"`
	Payload   map[string]string `json:"payload"`
	IsRead    bool              `json:"isRead"`
	CreatedAt string            `json:"createdAt"`
	ReadAt    *string           `json:"readAt"`
}

type unreadCountResponse struct {
	Total      int            `json:"total"`
	ByCategory map[string]int `json:"byCategory"`
}

type quietHoursResponse struct {
	Enabled      bool   `json:"enabled"`
	StartMinutes int    `json:"startMinutes"`
	EndMinutes   int    `json:"endMinutes"`
	StartTime    string `json:"startTime"`
	EndTime      string `json:"endTime"`
}

type preferencesResponse struct {
	HikmahEnabled           bool               `json:"hikmahEnabled"`
	HikmahEffectiveSendTime string             `json:"hikmahEffectiveSendTime"`
	Shifted                 bool               `json:"shifted"`
	PencapaianEnabled       bool               `json:"pencapaianEnabled"`
	GroupEnabled            bool               `json:"groupEnabled"`
	QuietHours              quietHoursResponse `json:"quietHours"`
}

type readAllResponse struct {
	UpdatedCount int `json:"updatedCount"`
	UnreadCount  int `json:"unreadCount"`
}

type updateNotificationRequest struct {
	IsRead *bool `json:"isRead"`
}

type readAllRequest struct {
	Category *string `json:"category"`
}

type updatePreferencesRequest struct {
	HikmahEnabled     *bool `json:"hikmahEnabled"`
	PencapaianEnabled *bool `json:"pencapaianEnabled"`
	GroupEnabled      *bool `json:"groupEnabled"`
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	params := pagination.FromRequest(r)
	query := usecase.ListQuery{
		UserID:     userID,
		Page:       params.Page,
		Limit:      params.Limit,
		Category:   optionalQuery(r, "category"),
		UnreadOnly: queryBool(r, "unreadOnly"),
	}

	// Settle today's verse before reading the list, so a reader the fan-out has
	// not reached yet still finds it. It is the lazy half of the fan-out and it is
	// best-effort: the list is the product, and a verse that could not be prepared
	// must not take the whole notification centre down with it. The push is never
	// sent from here anyway; the scheduler owns it.
	if backfillErr := h.notifications.BackfillTodayHikmah(r.Context(), userID); backfillErr != nil {
		h.logger.WarnContext(r.Context(), "backfill today's hikmah failed",
			"user_id", userID,
			"error", backfillErr,
		)
	}

	result, err := h.notifications.List(r.Context(), query)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	items := make([]itemResponse, 0, len(result.Items))

	for _, item := range result.Items {
		items = append(items, toItemResponse(item))
	}

	httpresponse.Paginated(w, http.StatusOK, items, result.Meta)
}

// Update marks one notification read or unread. It answers 204 unconditionally,
// including for an id that does not exist or belongs to someone else: the app
// has no use for the difference, and returning 404 would let the endpoint be
// used to probe for another reader's notification ids.
func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request updateNotificationRequest
	if err := decodeOptionalBody(r, &request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	// The endpoint's stated job is "mark read", so an absent field means read
	// rather than "do nothing". Marking unread has to be asked for explicitly.
	read := true
	if request.IsRead != nil {
		read = *request.IsRead
	}

	if _, err := h.notifications.MarkRead(r.Context(), idParam(r), userID, read); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.NoContent(w)
}

// ReadAll answers the one-step "mark everything read" action, so an empty body
// is valid and means every category.
func (h *Handler) ReadAll(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request readAllRequest
	if err := decodeOptionalBody(r, &request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	result, err := h.notifications.MarkAllRead(r.Context(), userID, request.Category)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, readAllResponse{
		UpdatedCount: result.UpdatedCount,
		UnreadCount:  result.UnreadCount,
	}, nil, r.Context())
}

func (h *Handler) UnreadCount(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	// Best-effort, same reason as the list: the count must render even when the
	// verse cannot be prepared.
	if backfillErr := h.notifications.BackfillTodayHikmah(r.Context(), userID); backfillErr != nil {
		h.logger.WarnContext(r.Context(), "backfill today's hikmah failed",
			"user_id", userID,
			"error", backfillErr,
		)
	}

	summary, err := h.notifications.UnreadCount(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	byCategory := make(map[string]int, len(summary.ByCategory))

	for category, count := range summary.ByCategory {
		byCategory[string(category)] = count
	}

	httpresponse.Respond(w, http.StatusOK, unreadCountResponse{
		Total:      summary.Total,
		ByCategory: byCategory,
	}, nil, r.Context())
}

func (h *Handler) GetPreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	view, err := h.notifications.GetPreferences(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, toPreferencesResponse(view), nil, r.Context())
}

// UpdatePreferences is also what the "switch off" action inside a verse's own
// notification calls, so silencing it is one step rather than a trip to settings.
func (h *Handler) UpdatePreferences(w http.ResponseWriter, r *http.Request) {
	userID, ok := authenticatedUser(w, r)
	if !ok {
		return
	}

	var request updatePreferencesRequest
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	view, err := h.notifications.UpdatePreferences(r.Context(), usecase.UpdatePreferencesInput{
		UserID:            userID,
		HikmahEnabled:     request.HikmahEnabled,
		PencapaianEnabled: request.PencapaianEnabled,
		GroupEnabled:      request.GroupEnabled,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Respond(w, http.StatusOK, toPreferencesResponse(view), nil, r.Context())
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

func optionalQuery(r *http.Request, key string) *string {
	value := r.URL.Query().Get(key)
	if strings.TrimSpace(value) == "" {
		return nil
	}

	return &value
}

func queryBool(r *http.Request, key string) bool {
	value := strings.ToLower(strings.TrimSpace(r.URL.Query().Get(key)))

	return value == "true" || value == "1"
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

func toItemResponse(item entity.Item) itemResponse {
	var readAt *string

	if item.ReadAt != nil {
		value := item.ReadAt.UTC().Format(time.RFC3339)
		readAt = &value
	}

	payload := item.Payload
	if payload == nil {
		payload = map[string]string{}
	}

	return itemResponse{
		ID:        item.ID,
		Category:  string(item.Category),
		Kind:      string(item.Kind),
		Title:     item.Title,
		Body:      item.Body,
		Payload:   payload,
		IsRead:    item.IsRead(),
		CreatedAt: item.CreatedAt.UTC().Format(time.RFC3339),
		ReadAt:    readAt,
	}
}

func toPreferencesResponse(view usecase.PreferencesView) preferencesResponse {
	return preferencesResponse{
		HikmahEnabled:           view.HikmahEnabled,
		HikmahEffectiveSendTime: view.EffectiveSendTime,
		Shifted:                 view.Shifted,
		PencapaianEnabled:       view.PencapaianEnabled,
		GroupEnabled:            view.GroupEnabled,
		QuietHours: quietHoursResponse{
			Enabled:      view.QuietHours.Enabled,
			StartMinutes: view.QuietHours.StartMinutes,
			EndMinutes:   view.QuietHours.EndMinutes,
			StartTime:    quiethours.FormatMinuteOfDay(view.QuietHours.StartMinutes),
			EndTime:      quiethours.FormatMinuteOfDay(view.QuietHours.EndMinutes),
		},
	}
}
