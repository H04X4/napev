// Command gateway is the single public entry point for the app and the admin panel.
package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"napev/pkg/auth"
	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/services/gateway/internal/config"
	"napev/services/gateway/internal/proxy"
)

func main() {
	log := logger.New("gateway")

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	tokens, err := auth.NewTokens(cfg.JWTSecret)
	if err != nil {
		log.Error("jwt", "err", err)
		os.Exit(1)
	}

	routes := []proxy.Route{
		// Mobile app.
		{Prefix: "/v1/auth/", Upstream: cfg.AuthURL, Access: proxy.Public, Strict: true},
		{Prefix: "/v1/auth/refresh", Upstream: cfg.AuthURL, Access: proxy.Public},
		{Prefix: "/v1/me", Upstream: cfg.AuthURL, Access: proxy.User},
		{Prefix: "/v1/catalog", Upstream: cfg.GenerationURL, Access: proxy.Public},
		{Prefix: "/v1/songs", Upstream: cfg.GenerationURL, Access: proxy.User},
		{Prefix: "/media/", Upstream: cfg.GenerationURL, Access: proxy.Public},
		{Prefix: "/v1/billing/", Upstream: cfg.BillingURL, Access: proxy.User},
		{Prefix: "/v1/billing/yoomoney/", Upstream: cfg.BillingURL, Access: proxy.Public},
		{Prefix: "/v1/billing/webhooks/", Upstream: cfg.BillingURL, Access: proxy.Public},
		{Prefix: "/v1/billing/return", Upstream: cfg.BillingURL, Access: proxy.Public},
		{Prefix: "/v1/billing/pay/", Upstream: cfg.BillingURL, Access: proxy.Public},
		{Prefix: "/v1/events", Upstream: cfg.AnalyticsURL, Access: proxy.Optional},
		{Prefix: "/v1/notifications", Upstream: cfg.NotifyURL, Access: proxy.User},

		// Admin panel (separate login and token audience).
		{Prefix: "/v1/admin/auth/login", Upstream: cfg.AuthURL, Access: proxy.Public, Strict: true},
		{Prefix: "/v1/admin/auth/", Upstream: cfg.AuthURL, Access: proxy.Admin},
		{Prefix: "/v1/admin/analytics/", Upstream: cfg.AnalyticsURL, Access: proxy.Admin},
		{Prefix: "/v1/admin/billing/", Upstream: cfg.BillingURL, Access: proxy.Admin},
		{Prefix: "/v1/admin/catalog", Upstream: cfg.GenerationURL, Access: proxy.Admin},
		{Prefix: "/v1/admin/songs", Upstream: cfg.GenerationURL, Access: proxy.Admin},
		{Prefix: "/v1/admin/notifications", Upstream: cfg.NotifyURL, Access: proxy.Admin},
	}

	router, err := proxy.New(routes, tokens, log, proxy.Options{
		InternalToken: cfg.InternalToken,
		CORSOrigins:   cfg.CORSOrigins,
		TrustProxy:    cfg.TrustProxy,
		RateRPS:       cfg.RateRPS,
		RateBurst:     cfg.RateBurst,
	})
	if err != nil {
		log.Error("routes", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	mux := http.NewServeMux()
	mux.Handle("GET /v1/admin/system", router.AdminOnly(router.SystemStatus([]proxy.Upstream{
		{Name: "auth", URL: cfg.AuthURL},
		{Name: "billing", URL: cfg.BillingURL},
		{Name: "generation", URL: cfg.GenerationURL},
		{Name: "analytics", URL: cfg.AnalyticsURL},
		{Name: "notify", URL: cfg.NotifyURL},
	})))
	mux.Handle("/", router)

	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, httpx.Standard(log, mux)); err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}
