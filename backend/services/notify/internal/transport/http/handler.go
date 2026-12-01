// Package http exposes the notify service over HTTP.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/pkg/id"
	"napev/pkg/notify"
	"napev/services/notify/internal/domain"
	"napev/services/notify/internal/service"
)

type Handler struct {
	svc           *service.Service
	log           *slog.Logger
	internalToken string
}

func New(svc *service.Service, log *slog.Logger, internalToken string) *Handler {
	return &Handler{svc: svc, log: log, internalToken: internalToken}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", httpx.Health)

	user := func(fn http.HandlerFunc) http.Handler { return auth.RequireUser(h.internalToken, fn) }
	admin := func(fn http.HandlerFunc) http.Handler { return auth.RequireAdmin(h.internalToken, fn) }
	internal := func(fn http.HandlerFunc) http.Handler { return httpx.RequireInternal(h.internalToken, fn) }

	// Mobile app.
	mux.Handle("GET /v1/notifications", user(h.inbox))
	mux.Handle("POST /v1/notifications/read", user(h.markRead))
	mux.Handle("PUT /v1/notifications/settings", user(h.settings))

	// Other services.
	mux.Handle("POST /internal/notifications", internal(h.notify))
	mux.Handle("DELETE /internal/users/{id}", internal(h.eraseUser))

	// Admin panel.
	mux.Handle("GET /v1/admin/notifications", admin(h.overview))
	mux.Handle("POST /v1/admin/notifications/broadcasts", admin(h.sendBroadcast))
	mux.Handle("DELETE /v1/admin/notifications/broadcasts/{id}", admin(h.deleteBroadcast))

	return httpx.Standard(h.log, mux)
}

func (h *Handler) inbox(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	inbox, err := h.svc.Inbox(r.Context(), auth.UserID(r), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, inbox)
}

func (h *Handler) markRead(w http.ResponseWriter, r *http.Request) {
	var req struct {
		IDs []string `json:"ids"` // empty: everything
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.MarkRead(r.Context(), auth.UserID(r), req.IDs); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) settings(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PushEnabled bool   `json:"push_enabled"`
		AppVersion  string `json:"app_version"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.SetPush(r.Context(), auth.UserID(r), req.PushEnabled, req.AppVersion); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) notify(w http.ResponseWriter, r *http.Request) {
	var n notify.Notification
	if err := httpx.Decode(w, r, &n); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.Notify(r.Context(), n); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *Handler) eraseUser(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("id")
	if !id.Valid(userID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	if err := h.svc.EraseUser(r.Context(), userID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	o, err := h.svc.Overview(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}

func (h *Handler) sendBroadcast(w http.ResponseWriter, r *http.Request) {
	var req domain.Broadcast
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	b, err := h.svc.SendBroadcast(r.Context(), auth.UserID(r), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, b)
}

func (h *Handler) deleteBroadcast(w http.ResponseWriter, r *http.Request) {
	broadcastID := r.PathValue("id")
	if !id.Valid(broadcastID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	if err := h.svc.DeleteBroadcast(r.Context(), broadcastID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation", validation.Message)
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Не найдено")
	default:
		httpx.Error(w, r, h.log, err)
	}
}
