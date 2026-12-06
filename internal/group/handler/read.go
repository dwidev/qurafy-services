package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/group/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/pagination"
	"qurafy-services/pkg/timeutil"
)

// Me — GET /groups/me. Grup tunggal yang diikuti, atau null (§6.1).
func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	view, err := h.groups.Me(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, view)
}

// Detail — GET /groups/{groupId}. Payload gabungan satu layar (§6.3).
func (h *Handler) Detail(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	detail, err := h.groups.Detail(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, detail)
}

// RelaySlots — GET /groups/{groupId}/relay-slots. Papan penuh berpaginasi (§6.4).
//
// Query: status, date (YYYY-MM-DD atau "today"), mine (true/false), sort
// (oldest|newest), page, limit.
func (h *Handler) RelaySlots(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	params := relaySlotsParams(r)

	opts := usecase.RelaySlotsOptions{
		Status: strings.TrimSpace(query.Get("status")),
	}

	// date: "today" → server resolve ke hari ini di zona host (klien tak perlu
	// tahu TZ grup); selain itu tanggal eksplisit YYYY-MM-DD.
	switch raw := strings.TrimSpace(query.Get("date")); {
	case raw == "":
	case strings.EqualFold(raw, "today"):
		opts.Today = true
	default:
		parsed, err := timeutil.ParseDate(raw)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "date must be YYYY-MM-DD or \"today\""), r.Context())
			return
		}
		opts.OnDate = &parsed
	}

	// mine: hanya giliran milik pemanggil. Terima "true"/"1"; selain itu false.
	switch raw := strings.TrimSpace(query.Get("mine")); raw {
	case "", "false", "0":
	case "true", "1":
		opts.Mine = true
	default:
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "mine must be true or false"), r.Context())
		return
	}

	// sort: oldest (bawaan) → terlama dulu; newest → terbaru dulu.
	switch strings.TrimSpace(query.Get("sort")) {
	case "", "oldest":
	case "newest":
		opts.NewestFirst = true
	default:
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "sort must be one of: oldest, newest"), r.Context())
		return
	}

	slots, meta, summary, err := h.groups.RelaySlots(r.Context(), chi.URLParam(r, "groupId"), userID, params, opts)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.PaginatedWithSummary(w, http.StatusOK, slots, meta, summary)
}

// Analytics — GET /groups/{groupId}/analytics?month=&year=. Read-only (§6.14).
// month/year memilih bulan consistency calendar; tanpa parameter = bulan
// berjalan di zona host.
func (h *Handler) Analytics(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	params := usecase.AnalyticsParams{}
	query := r.URL.Query()
	if raw := strings.TrimSpace(query.Get("month")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 12 {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "month must be 1-12"), r.Context())
			return
		}
		params.Month = n
	}
	if raw := strings.TrimSpace(query.Get("year")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 2000 || n > 2200 {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "year must be a valid calendar year"), r.Context())
			return
		}
		params.Year = n
	}
	if raw := strings.TrimSpace(query.Get("weekStart")); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "weekStart must be YYYY-MM-DD"))
			return
		}
		params.WeekStart = parsed
	}

	analytics, err := h.groups.Analytics(r.Context(), chi.URLParam(r, "groupId"), userID, params)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, analytics)
}

// MemberRelayAnalytics — GET /groups/{groupId}/analytics/relay/{userId}.
// Rincian porsi (relay slots) satu anggota; di-hit mobile saat kartu anggota
// di-tap (§6.14). Consent ditegakkan di usecase.
func (h *Handler) MemberRelayAnalytics(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	memberID := chi.URLParam(r, "userId")
	if strings.TrimSpace(memberID) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "userId is required"), r.Context())
		return
	}

	result, err := h.groups.MemberRelayAnalytics(r.Context(), chi.URLParam(r, "groupId"), userID, memberID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, result)
}

// History — GET /groups/history. Daftar riwayat grup (§6.15).
func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	summaries, err := h.groups.History(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, summaries)
}

// HistoryDetail — GET /groups/history/{groupId}. Detail riwayat (§6.16).
func (h *Handler) HistoryDetail(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	detail, err := h.groups.HistoryDetail(r.Context(), chi.URLParam(r, "groupId"), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, detail)
}

// Invitations — GET /groups/invitations. Undangan pending pemanggil (§6.17).
func (h *Handler) Invitations(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	invitations, err := h.groups.ListInvitations(r.Context(), userID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, invitations)
}

// UserSearch — GET /groups/user-search?q=&excludeIds= (§6.13).
func (h *Handler) UserSearch(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.userID(w, r)
	if !ok {
		return
	}

	query := r.URL.Query()
	excludeIDs := parseCSV(query.Get("excludeIds"))

	results, err := h.groups.SearchUsers(r.Context(), userID, query.Get("q"), excludeIDs)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, results)
}

// parseCSV memecah daftar yang dipisah koma, membuang entri kosong.
func parseCSV(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}

	return out
}

// decodeBody membaca JSON body ke target, membalas 400 bila bentuknya salah.
func decodeBody(w http.ResponseWriter, r *http.Request, target any) bool {
	if err := json.NewDecoder(r.Body).Decode(target); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return false
	}

	return true
}

// relaySlotsParams membaca paginasi papan giliran. Endpoint ini memakai 20 per
// halaman (§3.20.4), bukan DefaultLimit paket pagination (10), kecuali klien
// mengirim `limit` sendiri.
func relaySlotsParams(r *http.Request) pagination.Params {
	params := pagination.FromRequest(r)
	if strings.TrimSpace(r.URL.Query().Get("limit")) == "" {
		params.Limit = relaySlotsDefaultLimit
	}

	return params
}
