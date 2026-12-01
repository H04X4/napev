// Package http exposes the analytics service over HTTP.
package http

import (
	"log/slog"
	"net/http"
	"strconv"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/services/analytics/internal/domain"
	"napev/services/analytics/internal/service"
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

	mux.Handle("POST /internal/events", httpx.RequireInternal(h.internalToken, http.HandlerFunc(h.internalEvents)))
	mux.Handle("POST /v1/events", auth.Internal(h.internalToken, h.clientEvents))
	mux.Handle("GET /v1/admin/analytics/overview", auth.RequireAdmin(h.internalToken, h.overview))

	return httpx.Standard(h.log, mux)
}

type batch struct {
	Events []domain.Event `json:"events"`
}

func (h *Handler) internalEvents(w http.ResponseWriter, r *http.Request) {
	h.ingest(w, r, false)
}

// clientEvents accepts events from the app; the user id comes from the gateway, if signed in.
func (h *Handler) clientEvents(w http.ResponseWriter, r *http.Request) {
	h.ingest(w, r, true)
}

func (h *Handler) ingest(w http.ResponseWriter, r *http.Request, fromClient bool) {
	var b batch
	if err := httpx.Decode(w, r, &b); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	n, err := h.svc.Ingest(r.Context(), b.Events, fromClient, auth.UserID(r))
	if err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	httpx.JSON(w, http.StatusAccepted, map[string]int{"accepted": n})
}

func (h *Handler) overview(w http.ResponseWriter, r *http.Request) {
	days, _ := strconv.Atoi(r.URL.Query().Get("days"))
	o, err := h.svc.Overview(r.Context(), days)
	if err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	httpx.JSON(w, http.StatusOK, o)
}
