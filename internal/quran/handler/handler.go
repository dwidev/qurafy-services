package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/quran"
)

type Handler struct {
	quran *usecase.Service
}

const (
	defaultVersePage    = 1
	defaultVersePerPage = 20
	maxVersePerPage     = 50
)

func New(quran *usecase.Service) *Handler {
	return &Handler{quran: quran}
}

func (h *Handler) Metadata(w http.ResponseWriter, r *http.Request) {
	payload, err := h.quran.Metadata(r.Context())
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) Chapters(w http.ResponseWriter, r *http.Request) {
	payload, err := h.quran.Chapters(r.Context())
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) VersesByChapter(w http.ResponseWriter, r *http.Request) {
	chapter, ok := positiveInt(chi.URLParam(r, "chapter"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "chapter must be a positive integer"), r.Context())
		return
	}

	page, perPage, ok := versePaginationParams(r)
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "page must be positive and per_page must be between 1 and 50"), r.Context())
		return
	}

	audioRecitationID := audioParam(r)

	payload, meta, err := h.quran.VersesByChapter(r.Context(), chapter, page, perPage, audioRecitationID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Paginated(w, http.StatusOK, payload, meta)
}

func (h *Handler) VersesByJuz(w http.ResponseWriter, r *http.Request) {
	juz, ok := positiveInt(chi.URLParam(r, "juz"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "juz must be a positive integer"), r.Context())
		return
	}

	audioRecitationID := audioParam(r)

	payload, err := h.quran.VersesByJuz(r.Context(), juz, audioRecitationID)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) VersesBySchedule(w http.ResponseWriter, r *http.Request) {
	scheduleID := strings.TrimSpace(chi.URLParam(r, "id"))
	if scheduleID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "schedule id is required"), r.Context())
		return
	}

	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	audioRecitationID := audioParam(r)

	payload, err := h.quran.VersesBySchedule(r.Context(), scheduleID, userID, audioRecitationID)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

// VersesByRelaySlot — GET /quran/groups/{groupId}/relay-slots/{slotId}/verses.
// Ayat rentang satu porsi estafet grup; bentuk response sama dengan jalur
// personal, hanya identitasnya groupId+slotId.
func (h *Handler) VersesByRelaySlot(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(chi.URLParam(r, "groupId"))
	slotID := strings.TrimSpace(chi.URLParam(r, "slotId"))
	if groupID == "" || slotID == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "group id and slot id are required"), r.Context())
		return
	}

	userID := strings.TrimSpace(appmiddleware.UserID(r.Context()))
	if userID == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	audioRecitationID := audioParam(r)

	payload, err := h.quran.VersesByRelaySlot(r.Context(), groupID, slotID, userID, audioRecitationID)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) Recitations(w http.ResponseWriter, r *http.Request) {
	language := strings.TrimSpace(r.URL.Query().Get("language"))

	hasAyahAudio, ok := optionalBoolParam(r, "hasAyahAudio")
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "hasAyahAudio must be true or false"), r.Context())
		return
	}

	hasChapterAudio, ok := optionalBoolParam(r, "hasChapterAudio")
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "hasChapterAudio must be true or false"), r.Context())
		return
	}

	payload, err := h.quran.Recitations(r.Context(), usecase.ReciterFilter{
		Language:        language,
		HasAyahAudio:    hasAyahAudio,
		HasChapterAudio: hasChapterAudio,
	})
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) ReciterChapters(w http.ResponseWriter, r *http.Request) {
	param := chi.URLParam(r, "recitationId")
	if param == "" {
		param = chi.URLParam(r, "recitation_id")
	}
	recitationID, ok := positiveInt(param)
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer"), r.Context())
		return
	}

	payload, err := h.quran.ReciterChapters(r.Context(), recitationID)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) ChapterRecitation(w http.ResponseWriter, r *http.Request) {
	param := chi.URLParam(r, "recitationId")
	if param == "" {
		param = chi.URLParam(r, "recitation_id")
	}
	recitationID, ok := positiveInt(param)
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer"), r.Context())
		return
	}

	chapter, ok := positiveInt(chi.URLParam(r, "chapter"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "chapter must be a positive integer"), r.Context())
		return
	}

	payload, err := h.quran.ChapterRecitation(r.Context(), recitationID, chapter)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

func (h *Handler) AyahRecitation(w http.ResponseWriter, r *http.Request) {
	param := chi.URLParam(r, "recitationId")
	if param == "" {
		param = chi.URLParam(r, "recitation_id")
	}
	recitationID, ok := positiveInt(param)
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "recitationId must be a positive integer"), r.Context())
		return
	}

	verseKey := strings.TrimSpace(chi.URLParam(r, "verseKey"))
	if verseKey == "" {
		verseKey = strings.TrimSpace(chi.URLParam(r, "verse_key"))
	}
	if verseKey == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "verseKey is required"), r.Context())
		return
	}

	payload, err := h.quran.AyahRecitation(r.Context(), recitationID, verseKey)
	httpresponse.Respond(w, http.StatusOK, payload, err, r.Context())
}

// MushafPage — GET /quran/pages/{page}.
// Mengembalikan data per halaman mushaf Madinah (15 baris) untuk render
// vektor/glyph di mobile. Endpoint publik, tidak butuh Bearer token.
func (h *Handler) MushafPage(w http.ResponseWriter, r *http.Request) {
	page, ok := positiveInt(chi.URLParam(r, "page"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "page must be a positive integer between 1 and 604"), r.Context())
		return
	}

	audioRecitationID := audioParam(r)

	payload, err := h.quran.MushafPage(r.Context(), page, audioRecitationID)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=604800, immutable")
	httpresponse.Success(w, http.StatusOK, payload)
}

// Tafsir — GET /quran/tafsirs/{verseKey}?source=kemenag.
// Tafsir QF dibaca dari hasil sync; sumber non-QF diambil on-demand dan
// di-cache per ayat 24 jam.
func (h *Handler) Tafsir(w http.ResponseWriter, r *http.Request) {
	verseKey := strings.TrimSpace(chi.URLParam(r, "verseKey"))
	if verseKey == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "verseKey is required"), r.Context())
		return
	}

	source := strings.TrimSpace(r.URL.Query().Get("source"))

	payload, err := h.quran.Tafsir(r.Context(), verseKey, source)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	w.Header().Set("Cache-Control", "public, max-age=86400")
	httpresponse.Success(w, http.StatusOK, payload)
}

func positiveInt(value string) (int, bool) {
	parsed, err := strconv.Atoi(value)
	return parsed, err == nil && parsed > 0
}

// optionalBoolParam memisahkan "tidak dikirim" (nil) dari "false". Tanpa itu,
// filter false akan menyamar menjadi permintaan tanpa filter.
func optionalBoolParam(r *http.Request, name string) (*bool, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get(name))
	if raw == "" {
		return nil, true
	}

	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return nil, false
	}

	return &parsed, true
}

func audioParam(r *http.Request) int {
	if val := r.URL.Query().Get("audio"); val != "" {
		if parsed, ok := positiveInt(val); ok {
			return parsed
		}
	}
	return quran.DefaultRecitationID
}

func versePaginationParams(r *http.Request) (int, int, bool) {
	page := defaultVersePage
	perPage := defaultVersePerPage
	query := r.URL.Query()

	if value := query.Get("page"); value != "" {
		parsed, ok := positiveInt(value)
		if !ok {
			return 0, 0, false
		}

		page = parsed
	}

	if value := query.Get("per_page"); value != "" {
		parsed, ok := positiveInt(value)
		if !ok || parsed > maxVersePerPage {
			return 0, 0, false
		}

		perPage = parsed
	}

	return page, perPage, true
}
