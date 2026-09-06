package handler

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/quran/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	quran *usecase.Service
}

func New(quran *usecase.Service) *Handler {
	return &Handler{quran: quran}
}

func (h *Handler) Chapters(w http.ResponseWriter, r *http.Request) {
	payload, err := h.quran.Chapters(r.Context())
	httpresponse.Respond(w, http.StatusOK, payload, err)
}

func (h *Handler) VersesByChapter(w http.ResponseWriter, r *http.Request) {
	chapter, ok := positiveInt(chi.URLParam(r, "chapter"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "chapter must be a positive integer"))
		return
	}
	payload, err := h.quran.VersesByChapter(r.Context(), chapter)
	httpresponse.Respond(w, http.StatusOK, payload, err)
}

func (h *Handler) VersesByJuz(w http.ResponseWriter, r *http.Request) {
	juz, ok := positiveInt(chi.URLParam(r, "juz"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "juz must be a positive integer"))
		return
	}
	payload, err := h.quran.VersesByJuz(r.Context(), juz)
	httpresponse.Respond(w, http.StatusOK, payload, err)
}

func (h *Handler) VersesByPage(w http.ResponseWriter, r *http.Request) {
	page, ok := positiveInt(chi.URLParam(r, "page"))
	if !ok {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "page must be a positive integer"))
		return
	}
	payload, err := h.quran.VersesByPage(r.Context(), page)
	httpresponse.Respond(w, http.StatusOK, payload, err)
}

func positiveInt(value string) (int, bool) {
	parsed, err := strconv.Atoi(value)
	return parsed, err == nil && parsed > 0
}
