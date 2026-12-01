// Command generation writes lyrics, generates music and stores the finished songs.
package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"

	"napev/pkg/events"
	"napev/pkg/httpx"
	"napev/pkg/logger"
	"napev/pkg/notify"
	"napev/pkg/postgres"
	"napev/services/generation/internal/clients"
	"napev/services/generation/internal/config"
	"napev/services/generation/internal/lyrics"
	"napev/services/generation/internal/music"
	"napev/services/generation/internal/repository"
	"napev/services/generation/internal/service"
	"napev/services/generation/internal/storage"
	transport "napev/services/generation/internal/transport/http"
	"napev/services/generation/internal/worker"
	"napev/services/generation/migrations"
)

func main() {
	log := logger.New("generation")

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

	store, err := storage.NewLocal(cfg.MediaDir)
	if err != nil {
		log.Error("storage", "err", err)
		os.Exit(1)
	}

	var writer lyrics.Writer = lyrics.Template{}

	provider := music.NewBoppy(cfg.BoppyBaseURL, cfg.BoppyModel, cfg.BoppyBPM)

	publisher := events.New(cfg.AnalyticsURL, cfg.InternalToken, log)
	defer publisher.Close()
	notifier := notify.New(cfg.NotifyURL, cfg.InternalToken, log)
	defer notifier.Close()

	repo := repository.New(db)
	billing := clients.NewBilling(cfg.BillingURL, cfg.InternalToken)

	w := worker.New(repo, writer, provider, store, billing, publisher, notifier, log, worker.Options{
		Concurrency:     cfg.WorkerConcurrency,
		PollInterval:    cfg.PollInterval,
		Timeout:         cfg.GenerationTimeout,
		SongDurationSec: cfg.SongDurationSec,
	})
	svc := service.New(repo, store, billing, publisher, log, cfg.MaxActivePerUser, w.Wake)
	w.AttachService(svc)

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		w.Run(ctx)
	}()

	handler := transport.New(svc, store, log, cfg.InternalToken, transport.Info{MusicProvider: provider.Name(), LyricsProvider: writer.Name()})
	if err := httpx.Serve(ctx, log, cfg.HTTPAddr, handler.Routes()); err != nil {
		log.Error("server", "err", err)
		stop()
	}
	wg.Wait()
}
