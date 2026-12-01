// Command billing owns daily free limits, paid packages and payments.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // daily limits use Europe/Moscow even on hosts without zoneinfo

	"napev/pkg/events"
	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/pkg/notify"
	"napev/pkg/postgres"
	"napev/services/billing/internal/config"
	"napev/services/billing/internal/payment"
	"napev/services/billing/internal/repository"
	"napev/services/billing/internal/service"
	transport "napev/services/billing/internal/transport/http"
	"napev/services/billing/migrations"
)

func main() {
	log := logger.New("billing")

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

	// The YooMoney gateway reads the wallet and token through the service, because the
	// admin can connect or replace them at runtime.
	var svc *service.Service
	var gateway payment.Gateway
	switch cfg.PaymentProvider {
	case "yookassa":
		gateway = payment.NewYooKassa(cfg.YooKassaShopID, cfg.YooKassaSecretKey)
	case "yoomoney":
		gateway = payment.NewYooMoney(cfg.PublicBaseURL, func(ctx context.Context) (payment.YooMoneyCredentials, error) {
			return svc.YooMoneyCredentials(ctx)
		})
	default:
		log.Warn("payments disabled", "provider", cfg.PaymentProvider)
	}

	publisher := events.New(cfg.AnalyticsURL, cfg.InternalToken, log)
	defer publisher.Close()
	notifier := notify.New(cfg.NotifyURL, cfg.InternalToken, log)
	defer notifier.Close()

	svc = service.New(repository.New(db), gateway, publisher, notifier, log, cfg.PublicBaseURL, cfg.AppReturnURL, service.YooMoneyConfig{
		ClientID:           cfg.YooMoneyClientID,
		ClientSecret:       cfg.YooMoneyClientSecret,
		Wallet:             cfg.YooMoneyWallet,
		AccessToken:        cfg.YooMoneyAccessToken,
		NotificationSecret: cfg.YooMoneyNotificationSecret,
		SecretKey:          cfg.SecretKey,
	})

	// Safety net for lost YooMoney notifications; a no-op for other providers.
	go svc.RunYooMoneyAutoCheck(ctx)

	handler := transport.New(svc, log, cfg.InternalToken)
	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}
