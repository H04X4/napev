// Package http exposes the billing service over HTTP.
package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/pkg/id"
	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
	"napev/services/billing/internal/service"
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

	// Mobile app.
	mux.Handle("GET /v1/billing/balance", user(h.balance))
	mux.Handle("GET /v1/billing/packages", user(h.packages))
	mux.Handle("POST /v1/billing/purchases", user(h.createPurchase))
	mux.Handle("GET /v1/billing/purchases/{id}", user(h.purchase))

	// Payment providers and browser pages.
	mux.Handle("POST /v1/billing/webhooks/yookassa", pub(h.yookassaWebhook))
	mux.Handle("POST /v1/billing/webhooks/yoomoney", pub(h.yoomoneyWebhook))
	mux.Handle("GET /v1/billing/pay/{id}", pub(h.payPage))
	mux.Handle("GET /v1/billing/return", pub(h.returnPage))
	mux.Handle("GET /v1/billing/yoomoney/callback", pub(h.yoomoneyCallback))

	// Other services.
	mux.Handle("POST /internal/quota/reserve", pub(h.reserve))
	mux.Handle("POST /internal/quota/commit", pub(h.commit))
	mux.Handle("POST /internal/quota/release", pub(h.release))
	mux.Handle("GET /internal/info", pub(h.info))

	// Admin panel.
	mux.Handle("GET /v1/admin/billing/settings", admin(h.adminPricing))
	mux.Handle("PUT /v1/admin/billing/settings", admin(h.updateSettings))
	mux.Handle("POST /v1/admin/billing/packages", admin(h.createPackage))
	mux.Handle("PUT /v1/admin/billing/packages/{id}", admin(h.updatePackage))
	mux.Handle("DELETE /v1/admin/billing/packages/{id}", admin(h.deletePackage))
	mux.Handle("POST /v1/admin/billing/grants", admin(h.grant))
	mux.Handle("GET /v1/admin/billing/purchases", admin(h.recentPurchases))
	mux.Handle("GET /v1/admin/billing/provider", admin(h.providerStatus))
	mux.Handle("POST /v1/admin/billing/yoomoney/connect", admin(h.yoomoneyConnect))
	mux.Handle("POST /v1/admin/billing/yoomoney/disconnect", admin(h.yoomoneyDisconnect))
	mux.Handle("PUT /v1/admin/billing/yoomoney/keys", admin(h.yoomoneyKeys))
	mux.Handle("POST /v1/admin/billing/yoomoney/sync", admin(h.yoomoneySync))
	mux.Handle("GET /v1/admin/billing/payment-events", admin(h.paymentEvents))
	mux.Handle("POST /v1/admin/billing/purchases/{id}/check", admin(h.checkPurchase))
	mux.Handle("POST /v1/admin/billing/test-purchase", admin(h.createTestPurchase))
	mux.Handle("GET /v1/admin/billing/test-purchase/{id}", admin(h.testPurchase))

	return httpx.Standard(h.log, mux)
}

func (h *Handler) balance(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.Balance(r.Context(), auth.UserID(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, b)
}

func (h *Handler) packages(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Packages(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": p})
}

func (h *Handler) createPurchase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PackageID string `json:"package_id"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !id.Valid(req.PackageID) {
		h.fail(w, r, httpx.BadRequest("Некорректный пакет"))
		return
	}
	p, err := h.svc.CreatePurchase(r.Context(), auth.UserID(r), req.PackageID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, p)
}

func (h *Handler) purchase(w http.ResponseWriter, r *http.Request) {
	purchaseID := r.PathValue("id")
	if !id.Valid(purchaseID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	p, err := h.svc.Purchase(r.Context(), auth.UserID(r), purchaseID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) yookassaWebhook(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Event  string `json:"event"`
		Object struct {
			ID string `json:"id"`
		} `json:"object"`
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil || json.Unmarshal(raw, &body) != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", "invalid webhook")
		return
	}
	if err := h.svc.HandleWebhook(r.Context(), body.Object.ID); err != nil {
		// A non-2xx answer makes YooKassa retry later.
		h.log.Error("yookassa webhook", "err", err, "event", body.Event, "payment_id", body.Object.ID)
		httpx.WriteError(w, http.StatusInternalServerError, "retry", "retry later")
		return
	}
	w.WriteHeader(http.StatusOK)
}

type quotaRequest struct {
	UserID       string `json:"user_id"`
	GenerationID string `json:"generation_id"`
}

func (h *Handler) reserve(w http.ResponseWriter, r *http.Request) {
	var req quotaRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if !id.Valid(req.UserID) || !id.Valid(req.GenerationID) {
		h.fail(w, r, httpx.BadRequest("user_id и generation_id обязательны"))
		return
	}
	source, err := h.svc.Reserve(r.Context(), req.UserID, req.GenerationID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"source": source})
}

func (h *Handler) commit(w http.ResponseWriter, r *http.Request) {
	var req quotaRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.Commit(r.Context(), req.GenerationID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) release(w http.ResponseWriter, r *http.Request) {
	var req quotaRequest
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.Release(r.Context(), req.GenerationID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) adminPricing(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.AdminPricing(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) updateSettings(w http.ResponseWriter, r *http.Request) {
	var req domain.Settings
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	s, err := h.svc.UpdateSettings(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, s)
}

func (h *Handler) createPackage(w http.ResponseWriter, r *http.Request) {
	var req domain.Package
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.svc.CreatePackage(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, p)
}

func (h *Handler) updatePackage(w http.ResponseWriter, r *http.Request) {
	var req domain.Package
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	req.ID = r.PathValue("id")
	if !id.Valid(req.ID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	p, err := h.svc.UpdatePackage(r.Context(), req)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) deletePackage(w http.ResponseWriter, r *http.Request) {
	packageID := r.PathValue("id")
	if !id.Valid(packageID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	archived, err := h.svc.DeletePackage(r.Context(), packageID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"archived": archived})
}

func (h *Handler) grant(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID  string `json:"user_id"`
		Credits int    `json:"credits"`
		Reason  string `json:"reason"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	balance, err := h.svc.Grant(r.Context(), req.UserID, req.Credits, req.Reason)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"paid_credits": balance})
}

func (h *Handler) recentPurchases(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.RecentPurchases(r.Context(), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		httpx.WriteError(w, http.StatusUnprocessableEntity, "validation", validation.Message)
	case errors.Is(err, domain.ErrQuotaExceeded):
		httpx.WriteError(w, http.StatusPaymentRequired, "quota_exceeded", "Бесплатные песни на сегодня закончились")
	case errors.Is(err, domain.ErrNotFound):
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Не найдено")
	case errors.Is(err, domain.ErrPackageInactive):
		httpx.WriteError(w, http.StatusConflict, "package_inactive", "Этот пакет больше не продаётся")
	case errors.Is(err, domain.ErrPaymentsOff):
		httpx.WriteError(w, http.StatusServiceUnavailable, "payments_unavailable", "Оплата временно недоступна")
	case errors.Is(err, service.ErrOAuthState):
		httpx.WriteError(w, http.StatusForbidden, "oauth_state", "Ссылка подключения устарела. Начните подключение заново из админки.")
	default:
		httpx.Error(w, r, h.log, err)
	}
}

func (h *Handler) info(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]string{"payment_provider": h.svc.ProviderName()})
}

func (h *Handler) providerStatus(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.ProviderStatus(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, st)
}

func (h *Handler) yoomoneyConnect(w http.ResponseWriter, r *http.Request) {
	req, err := h.svc.StartYooMoneyConnect(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, req)
}

func (h *Handler) yoomoneyDisconnect(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DisconnectYooMoney(r.Context()); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) yoomoneyKeys(w http.ResponseWriter, r *http.Request) {
	var req service.YooMoneyKeysInput
	if err := httpx.Decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if err := h.svc.SaveYooMoneyKeys(r.Context(), req); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) yoomoneySync(w http.ResponseWriter, r *http.Request) {
	res, err := h.svc.SyncYooMoney(r.Context(), domain.EventManualCheck)
	if err != nil {
		var validation *domain.ValidationError
		if errors.As(err, &validation) {
			h.fail(w, r, err)
			return
		}
		// The admin sees why the check failed instead of a generic error.
		h.log.Warn("yoomoney sync", "err", err)
		httpx.WriteError(w, http.StatusBadGateway, "provider_error", "Проверка не удалась — подробности в журнале ниже")
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) paymentEvents(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	items, err := h.svc.PaymentEvents(r.Context(), limit)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) checkPurchase(w http.ResponseWriter, r *http.Request) {
	purchaseID := r.PathValue("id")
	if !id.Valid(purchaseID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	res, err := h.svc.CheckPurchase(r.Context(), purchaseID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (h *Handler) createTestPurchase(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PackageID     string `json:"package_id"`
		AmountKopecks int    `json:"amount_kopecks"`
	}
	if r.ContentLength > 0 {
		if err := httpx.Decode(w, r, &req); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if req.PackageID != "" && !id.Valid(req.PackageID) {
		h.fail(w, r, httpx.BadRequest("Некорректный пакет"))
		return
	}
	p, err := h.svc.CreateTestPurchase(r.Context(), auth.UserID(r), req.PackageID, req.AmountKopecks)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, p)
}

func (h *Handler) testPurchase(w http.ResponseWriter, r *http.Request) {
	purchaseID := r.PathValue("id")
	if !id.Valid(purchaseID) {
		h.fail(w, r, domain.ErrNotFound)
		return
	}
	p, err := h.svc.TestPurchase(r.Context(), purchaseID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.JSON(w, http.StatusOK, p)
}

func (h *Handler) yoomoneyWebhook(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := r.ParseForm(); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "bad_request", "invalid form")
		return
	}
	err := h.svc.HandleYooMoneyNotification(r.Context(), r.PostForm)
	switch {
	case errors.Is(err, payment.ErrBadSignature):
		// Rejected, but YooMoney retries (in 10 minutes, in an hour): fixing the secret
		// in the panel in the meantime still gets the payment credited.
		h.log.Warn("yoomoney notification with bad signature", "operation_id", r.PostForm.Get("operation_id"))
		httpx.WriteError(w, http.StatusForbidden, "bad_signature", "bad signature")
	case err != nil:
		// A non-2xx answer makes YooMoney retry the notification.
		h.log.Error("yoomoney notification", "err", err, "label", r.PostForm.Get("label"))
		httpx.WriteError(w, http.StatusInternalServerError, "retry", "retry later")
	default:
		w.WriteHeader(http.StatusOK)
	}
}

func (h *Handler) yoomoneyCallback(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if e := q.Get("error"); e != "" {
		h.renderMessage(w, "ЮMoney", toneWarn, "Подключение отменено", "ЮMoney вернул: "+e+". Попробуйте ещё раз из админки.", nil)
		return
	}
	wallet, err := h.svc.FinishYooMoneyConnect(r.Context(), q.Get("code"), q.Get("state"))
	if err != nil {
		h.log.Error("yoomoney connect", "err", err)
		msg := "Не удалось подключить кошелёк. Проверьте client_id и client_secret в админке и начните подключение заново."
		var validation *domain.ValidationError
		switch {
		case errors.Is(err, service.ErrOAuthState):
			msg = "Ссылка подключения устарела или открыта не из админки. Начните заново со страницы «Проверка»."
		case errors.As(err, &validation):
			msg = validation.Message
		}
		h.renderMessage(w, "ЮMoney", toneWarn, "Кошелёк не подключён", msg, nil)
		return
	}
	h.renderMessage(w, "ЮMoney", toneOK, "Кошелёк подключён", "Оплаты будут приходить на кошелёк "+wallet+", токен сохранён. Закройте вкладку и вернитесь в админку.", nil)
}
