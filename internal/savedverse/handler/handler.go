package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	appmiddleware "qurafy-services/internal/middleware"
	"qurafy-services/internal/savedverse/entity"
	"qurafy-services/internal/savedverse/usecase"
	"qurafy-services/pkg/apperror"
	"qurafy-services/pkg/httpresponse"
)

type Handler struct {
	savedverse *usecase.Service
}

func New(savedverse *usecase.Service) *Handler {
	return &Handler{savedverse: savedverse}
}

type toggleFavoriteRequest struct {
	SurahNumber int `json:"surahNumber"`
	VerseNumber int `json:"verseNumber"`
}

type createBookmarkRequest struct {
	SurahNumber int    `json:"surahNumber"`
	VerseNumber int    `json:"verseNumber"`
	Note        string `json:"note"`
}

type updateBookmarkNoteRequest struct {
	Note string `json:"note"`
}

type deleteVerseRequest struct {
	SurahNumber int    `json:"surahNumber"`
	VerseNumber int    `json:"verseNumber"`
	Type        string `json:"type"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	query := r.URL.Query()
	page, _ := strconv.Atoi(query.Get("page"))
	limit, _ := strconv.Atoi(query.Get("limit"))

	var verseType *entity.SavedVerseType
	if typeStr := strings.TrimSpace(query.Get("type")); typeStr != "" {
		t := entity.SavedVerseType(typeStr)
		verseType = &t
	}

	out, err := h.savedverse.List(r.Context(), usecase.ListSavedVersesInput{
		UserID: userID,
		Type:   verseType,
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Paginated(w, http.StatusOK, out.Items, out.Pagination)
}

func (h *Handler) ToggleFavorite(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var req toggleFavoriteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	res, err := h.savedverse.ToggleFavorite(r.Context(), usecase.ToggleFavoriteInput{
		UserID:      userID,
		SurahNumber: req.SurahNumber,
		VerseNumber: req.VerseNumber,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	msg := "Ayat berhasil ditambahkan ke favorit"
	if !res.IsFavorite {
		msg = "Ayat berhasil dihapus dari favorit"
	}

	httpresponse.JSON(w, http.StatusOK, httpresponse.Response{
		Code:    "200",
		Message: msg,
		Data:    res,
	})
}

func (h *Handler) CreateBookmark(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	var req createBookmarkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	res, err := h.savedverse.CreateOrUpsertBookmark(r.Context(), usecase.CreateBookmarkInput{
		UserID:      userID,
		SurahNumber: req.SurahNumber,
		VerseNumber: req.VerseNumber,
		Note:        req.Note,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusCreated, res)
}

func (h *Handler) UpdateBookmarkNote(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) == "" {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "bookmark ID is required"), r.Context())
		return
	}

	var req updateBookmarkNoteRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid JSON body"), r.Context())
		return
	}

	res, err := h.savedverse.UpdateBookmarkNote(r.Context(), usecase.UpdateBookmarkNoteInput{
		UserID: userID,
		ID:     id,
		Note:   req.Note,
	})
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.JSON(w, http.StatusOK, httpresponse.Response{
		Code:    "200",
		Message: "Catatan tadabbur berhasil diperbarui",
		Data:    res,
	})
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	id := chi.URLParam(r, "id")
	if strings.TrimSpace(id) != "" {
		if err := h.savedverse.DeleteByID(r.Context(), userID, id); err != nil {
			httpresponse.AppError(w, err, r.Context())
			return
		}
		httpresponse.Message(w, http.StatusOK, "Simpanan ayat berhasil dihapus")
		return
	}

	// Delete by query params or body (surahNumber & verseNumber)
	query := r.URL.Query()
	surahStr := query.Get("surahNumber")
	if surahStr == "" {
		surahStr = query.Get("surah")
	}
	verseStr := query.Get("verseNumber")
	if verseStr == "" {
		verseStr = query.Get("verse")
	}
	typeStr := query.Get("type")

	var surahNumber, verseNumber int
	var err error

	if surahStr != "" && verseStr != "" {
		surahNumber, err = strconv.Atoi(surahStr)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid surahNumber"), r.Context())
			return
		}
		verseNumber, err = strconv.Atoi(verseStr)
		if err != nil {
			httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "invalid verseNumber"), r.Context())
			return
		}
	} else if r.Body != nil && r.ContentLength > 0 {
		var req deleteVerseRequest
		if decodeErr := json.NewDecoder(r.Body).Decode(&req); decodeErr == nil {
			surahNumber = req.SurahNumber
			verseNumber = req.VerseNumber
			if typeStr == "" {
				typeStr = req.Type
			}
		}
	}

	if surahNumber <= 0 || verseNumber <= 0 {
		httpresponse.AppError(w, apperror.WithMessage(apperror.ErrInvalidRequest, "surahNumber and verseNumber (or ID path) are required"), r.Context())
		return
	}

	var verseType *entity.SavedVerseType
	if trimmed := strings.TrimSpace(typeStr); trimmed != "" {
		t := entity.SavedVerseType(trimmed)
		verseType = &t
	}

	if err := h.savedverse.DeleteByVerse(r.Context(), usecase.DeleteByVerseInput{
		UserID:      userID,
		SurahNumber: surahNumber,
		VerseNumber: verseNumber,
		Type:        verseType,
	}); err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Message(w, http.StatusOK, "Simpanan ayat berhasil dihapus")
}

func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	userID := appmiddleware.UserID(r.Context())
	if strings.TrimSpace(userID) == "" {
		httpresponse.AppError(w, apperror.ErrUnauthorized, r.Context())
		return
	}

	surahStr := r.URL.Query().Get("surahNumber")
	if surahStr == "" {
		surahStr = r.URL.Query().Get("surah")
	}
	surahNumber, err := strconv.Atoi(surahStr)
	if err != nil || surahNumber < 1 || surahNumber > 114 {
		httpresponse.AppError(w, usecase.ErrOutOfBoundsVerse, r.Context())
		return
	}

	res, err := h.savedverse.GetStatusBySurah(r.Context(), userID, surahNumber)
	if err != nil {
		httpresponse.AppError(w, err, r.Context())
		return
	}

	httpresponse.Success(w, http.StatusOK, res)
}
