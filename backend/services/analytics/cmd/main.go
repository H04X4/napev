// Command analytics collects product events and serves the admin dashboard numbers.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata"

	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/pkg/postgres"
	"napev/services/analytics/internal/config"
	"napev/services/analytics/internal/repository"
	"napev/services/analytics/internal/service"
	transport "napev/services/analytics/internal/transport/http"
	"napev/services/analytics/migrations"
)

func main() {
	log := logger.New("analytics")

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

	svc, err := service.New(repository.New(db), cfg.Timezone)
	if err != nil {
		log.Error("timezone", "err", err)
		os.Exit(1)
	}

	handler := transport.New(svc, log, cfg.InternalToken)
	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}
