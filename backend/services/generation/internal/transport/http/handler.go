// Package http exposes the generation service over HTTP.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/pkg/id"
	"napev/services/generation/internal/domain"
	"napev/services/generation/internal/service"
	"napev/services/generation/internal/storage"
)

type Handler struct {
	svc           *service.Service
	storage       storage.Storage
	log           *slog.Logger
	internalToken string
	providers     Info
}

// Info describes the configured providers for the admin "Проверка" page.
type Info struct {
	MusicProvider  string `json:"music_provider"`
	LyricsProvider string `json:"lyrics_provider"`
}

func New(svc *service.Service, store storage.Storage, log *slog.Logger, internalToken string, info Info) *Handler {
	return &Handler{svc: svc, storage: store, log: log, internalToken: internalToken, providers: info}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpx.Health)

	pub := func(fn http.HandlerFunc) http.Handler { return auth.Internal(h.internalToken, fn) }
	user := func(fn http.HandlerFunc) http.Handler { return auth.RequireUser(h.internalToken, fn) }
	admin := func(fn http.HandlerFunc) http.Handler { return auth.RequireAdmin(h.internalToken, fn) }

	mux.Handle("GET /v1/catalog", pub(h.catalog))
	mux.Handle("GET /media/", httpx.RequireInternal(h.internalToken, h.storage.Handler()))

	mux.Handle("POST /v1/songs", user(h.createSong))
	mux.Handle("GET /v1/songs", user(h.listSongs))
	mux.Handle("GET /v1/songs/{id}", user(h.getSong))
	mux.Handle("PATCH /v1/songs/{id}", user(h.updateSong))
	mux.Handle("DELETE /v1/songs/{id}", user(h.deleteSong))

	mux.Handle("GET /v1/admin/catalog", admin(h.adminCatalog))
	mux.Handle("POST /v1/admin/catalog", admin(h.createCatalogItem))
	mux.Handle("PUT /v1/admin/catalog/{id}", admin(h.updateCatalogItem))
	mux.Handle("DELETE /v1/admin/catalog/{id}", admin(h.deleteCatalogItem))
	mux.Handle("GET /v1/admin/songs", admin(h.adminSongs))
	mux.Handle("POST /v1/admin/songs/test", admin(h.testSong))
	mux.Handle("GET /v1/admin/songs/test/{id}", admin(h.getTestSong))
	mux.Handle("GET /internal/info", pub(h.info))
	mux.Handle("DELETE /internal/users/{id}/songs", pub(h.eraseUser))

	return httpx.Standard(h.log, mux)
}

func (h *Handler) catalog(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Catalog(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) createSong(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateSong
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	song, err := h.svc.CreateSong(r.Context(), auth.UserID(r), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, song)
}

func (h *Handler) listSongs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	songs, next, err := h.svc.Songs(r.Context(), auth.UserID(r), limit, r.URL.Query().Get("cursor"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": songs, "next_cursor": next})
}

func (h *Handler) getSong(w http.ResponseWriter, r *http.Request) {
	songID := r.PathValue("id")
	if !id.Valid(songID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	song, err := h.svc.Song(r.Context(), auth.UserID(r), songID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, song)
}

func (h *Handler) updateSong(w http.ResponseWriter, r *http.Request) {
	songID := r.PathValue("id")
	if !id.Valid(songID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	var req service.UpdateSong
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	song, err := h.svc.UpdateSong(r.Context(), auth.UserID(r), songID, req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, song)
}

func (h *Handler) deleteSong(w http.ResponseWriter, r *http.Request) {
	songID := r.PathValue("id")
	if !id.Valid(songID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	if err := h.svc.DeleteSong(r.Context(), auth.UserID(r), songID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminCatalog(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.AdminCatalog(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, c)
}

func (h *Handler) createCatalogItem(w http.ResponseWriter, r *http.Request) {
	var req domain.CatalogItem
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	item, err := h.svc.CreateCatalogItem(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, item)
}

func (h *Handler) updateCatalogItem(w http.ResponseWriter, r *http.Request) {
	var req domain.CatalogItem
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	req.ID = r.PathValue("id")
	if !id.Valid(req.ID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	item, err := h.svc.UpdateCatalogItem(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, item)
}

func (h *Handler) deleteCatalogItem(w http.ResponseWriter, r *http.Request) {
	itemID := r.PathValue("id")
	if !id.Valid(itemID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	if err := h.svc.DeleteCatalogItem(r.Context(), itemID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminSongs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	songs, err := h.svc.AdminSongs(r.Context(), limit, r.URL.Query().Get("status"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, songs)
}

func (h *Handler) testSong(w http.ResponseWriter, r *http.Request) {
	var req domain.CreateSong
	if r.ContentLength > 0 {
		if err := httpx.Decode(w, r, &req); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	song, err := h.svc.CreateTestSong(r.Context(), auth.UserID(r), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, song)
}

func (h *Handler) getTestSong(w http.ResponseWriter, r *http.Request) {
	songID := r.PathValue("id")
	if !id.Valid(songID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	song, err := h.svc.TestSong(r.Context(), auth.UserID(r), songID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, song)
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, h.providers)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var validation *domain.ValidationError
	var apiErr *httpx.APIError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation", validation.Message)
	case errors.As(err, &apiErr):
		httpx.Error(w, r, h.log, apiErr)
	case errors.Is(err, domain.ErrQuotaExceeded):
		httpx.WriteError(w, http.StatusPaymentRequired, "quota_exceeded", "Бесплатные песни на сегодня закончились")
	case errors.Is(err, domain.ErrTooManyActive):
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_active", "Дождитесь, пока допишутся предыдущие песни")
	case errors.Is(err, domain.ErrStillWorking):
		httpx.WriteError(w, http.StatusConflict, "still_working", "Песня ещё создаётся — удалить её можно после")
	case errors.Is(err, domain.ErrDuplicateSlug):
		httpx.WriteError(w, http.StatusConflict, "duplicate_slug", "Элемент с таким кодом уже есть")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Не найдено")
	default:
		httpx.Error(w, r, h.log, err)
	}
}

// eraseUser is called by the auth service when a person deletes their account.
func (h *Handler) eraseUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !id.Valid(userID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	n, err := h.svc.EraseUser(r.Context(), userID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.log.Info("user songs erased", "user_id", userID, "songs", n)
	w.WriteHeader(http.StatusNoContent)
}
