// Command notify keeps notification inboxes: automatic messages about songs and payments,
// and broadcasts written in the admin panel. The app polls it.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/pkg/postgres"
	"napev/services/notify/internal/config"
	"napev/services/notify/internal/repository"
	"napev/services/notify/internal/service"
	transport "napev/services/notify/internal/transport/http"
	"napev/services/notify/migrations"
)

func main() {
	log := logger.New("notify")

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

	handler := transport.New(service.New(repository.New(db), log), log, cfg.InternalToken)
	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Error("server", "err", err)
		os.Exit(1)
	}
}
