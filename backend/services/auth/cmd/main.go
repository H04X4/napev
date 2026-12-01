// Command auth is the sign-in service: VK ID, Yandex ID, sessions and admin login.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"napev/pkg/auth"
	"napev/pkg/events"
	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/pkg/postgres"
	"napev/services/auth/internal/clients"
	"napev/services/auth/internal/config"
	"napev/services/auth/internal/domain"
	"napev/services/auth/internal/provider"
	"napev/services/auth/internal/repository"
	"napev/services/auth/internal/service"
	transport "napev/services/auth/internal/transport/http"
	"napev/services/auth/migrations"
)

func main() {
	log := logger.New("auth")

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	db, err := postgres.Connect(ctx, log, cfg.DatabaseURL)
	if err != nil {
		log.Error("database", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	if err := postgres.Migrate(ctx, log, db, migrations.FS); err != nil {
		log.Error("migrations", "err", err)
		os.Exit(1)
	}

	tokens, err := auth.NewTokens(cfg.JWTSecret)
	if err != nil {
		log.Error("jwt", "err", err)
		os.Exit(1)
	}

	publisher := events.New(cfg.AnalyticsURL, cfg.InternalToken, log)
	defer publisher.Close()

	verifiers := map[domain.Provider]provider.Verifier{}
	if cfg.VKClientID != "" {
		verifiers[domain.ProviderVK] = provider.NewVK(cfg.VKClientID)
	}
	if cfg.YandexClientID != "" {
		verifiers[domain.ProviderYandex] = provider.NewYandex(cfg.YandexClientID)
	}
	if len(verifiers) == 0 {
		log.Warn("no sign-in providers configured: set VK_CLIENT_ID and YANDEX_CLIENT_ID")
	}

	svc := service.New(repository.New(db), clients.NewErasers(cfg.GenerationURL, cfg.NotifyURL, cfg.InternalToken), tokens, verifiers, publisher, log, service.Options{
		AccessTTL:  cfg.AccessTokenTTL,
		RefreshTTL: cfg.RefreshTokenTTL,
		AdminTTL:   cfg.AdminTokenTTL,
	})
	if err := svc.EnsureAdmin(ctx, cfg.AdminEmail, cfg.AdminPassword); err != nil {
		log.Error("bootstrap admin", "err", err)
		os.Exit(1)
	}

	handler := transport.New(svc, log, cfg.InternalToken)
	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}
