package handler

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"qurafy-services/internal/inspiration/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
	"qurafy-services/pkg/i18n"
)

type Handler struct {
	inspiration *usecase.Service
}

func New(inspiration *usecase.Service) *Handler {
	return &Handler{inspiration: inspiration}
}

// Categories — GET /inspiration/categories?lang=id.
func (h *Handler) Categories(w http.ResponseWriter, r *http.Request) {
	locale, ok := requestLocale(w, r)
	if !ok {
		return
	}

	httpresponse.Success(w, http.StatusOK, h.inspiration.Categories(locale))
}

// Category — GET /inspiration/categories/{slug}?lang=id.
func (h *Handler) Category(w http.ResponseWriter, r *http.Request) {
	locale, ok := requestLocale(w, r)
	if !ok {
		return
	}

	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	if slug == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "slug is required"))
		return
	}

	detail, err := h.inspiration.Category(r.Context(), locale, slug)
	if err != nil {
		httpresponse.AppError(w, err)
		return
	}

	httpresponse.Success(w, http.StatusOK, detail)
}

// requestLocale accepts only the two supported codes. An absent lang keeps the
// request locale the middleware already resolved: Accept-Language first, then
// the stored user language for an authenticated caller.
func requestLocale(w http.ResponseWriter, r *http.Request) (i18n.Locale, bool) {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang"))) {
	case "":
		return i18n.FromContext(r.Context()), true
	case string(i18n.LocaleID):
		return i18n.LocaleID, true
	case string(i18n.LocaleEN):
		return i18n.LocaleEN, true
	default:
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "lang must be id or en"))
		return "", false
	}
}
