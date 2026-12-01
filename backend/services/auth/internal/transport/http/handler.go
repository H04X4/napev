// Package http exposes the auth service over HTTP.
package http

import (
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/services/auth/internal/domain"
	"napev/services/auth/internal/service"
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

	pub := func(fn http.HandlerFunc) http.Handler { return auth.Internal(h.internalToken, fn) }
	user := func(fn http.HandlerFunc) http.Handler { return auth.RequireUser(h.internalToken, fn) }
	admin := func(fn http.HandlerFunc) http.Handler { return auth.RequireAdmin(h.internalToken, fn) }

	mux.Handle("POST /v1/auth/vk", pub(h.signIn(domain.ProviderVK)))
	mux.Handle("POST /v1/auth/yandex", pub(h.signIn(domain.ProviderYandex)))
	mux.Handle("POST /v1/auth/refresh", pub(h.refresh))
	mux.Handle("POST /v1/auth/logout", pub(h.logout))

	mux.Handle("GET /v1/me", user(h.me))
	mux.Handle("DELETE /v1/me", user(h.deleteMe))

	mux.Handle("POST /v1/admin/auth/login", pub(h.adminLogin))
	mux.Handle("GET /v1/admin/auth/me", admin(h.adminMe))

	return httpx.Standard(h.log, mux)
}

type signInRequest struct {
	AccessToken string `json:"access_token"`
	DeviceID    string `json:"device_id"`
}

func (h *Handler) signIn(p domain.Provider) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req signInRequest
		if err := httpx.Decode(w, r, &req); err != nil {
			httpx.Error(w, r, h.log, err)
			return
		}
		if strings.TrimSpace(req.AccessToken) == "" {
			httpx.Error(w, r, h.log, httpx.BadRequest("Не передан токен провайдера"))
			return
		}
		session, err := h.svc.SignIn(r.Context(), p, req.AccessToken, req.DeviceID)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		httpx.JSON(w, http.StatusOK, session)
	}
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token"`
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	session, err := h.svc.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, session)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	if err := h.svc.Logout(r.Context(), req.RefreshToken); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	user, err := h.svc.Me(r.Context(), auth.UserID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, user)
}

func (h *Handler) deleteMe(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteAccount(r.Context(), auth.UserID(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, r, h.log, err)
		return
	}
	session, err := h.svc.AdminLogin(r.Context(), req.Email, req.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, session)
}

func (h *Handler) adminMe(w http.ResponseWriter, r *http.Request) {
	admin, err := h.svc.AdminMe(r.Context(), auth.UserID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, admin)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, domain.ErrProviderRejected):
		h.log.Info("provider rejected token", "err", err)
		httpx.WriteError(w, http.StatusUnauthorized, "provider_rejected", "Не удалось подтвердить вход. Попробуйте ещё раз.")
	case errors.Is(err, domain.ErrProviderDisabled):
		httpx.WriteError(w, http.StatusNotFound, "provider_disabled", "Этот способ входа сейчас недоступен")
	case errors.Is(err, domain.ErrRefreshInvalid), errors.Is(err, domain.ErrRefreshReused):
		httpx.WriteError(w, http.StatusUnauthorized, "session_expired", "Сессия истекла, войдите снова")
	case errors.Is(err, domain.ErrInvalidCredentials):
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "Неверная почта или пароль")
	case errors.Is(err, domain.ErrTooManyAttempts):
		httpx.WriteError(w, http.StatusTooManyRequests, "too_many_attempts", "Слишком много попыток. Подождите 15 минут.")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Аккаунт не найден")
	default:
		httpx.Error(w, r, h.log, err)
	}
}
