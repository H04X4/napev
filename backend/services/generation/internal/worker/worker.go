// Package worker moves songs through the pipeline:
// queued → writing_lyrics → composing (submit, then poll) → ready | failed.
//
// State lives in Postgres, so the service can restart or scale out at any point:
// a song is leased with FOR UPDATE SKIP LOCKED and picked up again when the lease expires.
package worker

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"time"

	"napev/pkg/events"
	"napev/pkg/notify"
	"napev/services/generation/internal/clients"
	"napev/services/generation/internal/domain"
	"napev/services/generation/internal/lyrics"
	"napev/services/generation/internal/music"
	"napev/services/generation/internal/repository"
	"napev/services/generation/internal/service"
	"napev/services/generation/internal/storage"
)

type Options struct {
	Concurrency     int
	PollInterval    time.Duration
	Timeout         time.Duration
	SongDurationSec int
	MaxAttempts     int
}

type Worker struct {
	repo    *repository.Repository
	svc     *service.Service
	writer  lyrics.Writer
	music   music.Provider
	storage storage.Storage
	billing *clients.Billing
	events  events.Publisher
	notify  notify.Sender
	log     *slog.Logger
	opts    Options
	wakeCh  chan struct{}
}

func New(repo *repository.Repository, writer lyrics.Writer, provider music.Provider, store storage.Storage,
	billing *clients.Billing, pub events.Publisher, notifier notify.Sender, log *slog.Logger, opts Options) *Worker {
	if opts.Concurrency < 1 {
		opts.Concurrency = 1
	}
	if opts.MaxAttempts < 1 {
		opts.MaxAttempts = 6
	}
	return &Worker{
		repo: repo, writer: writer, music: provider, storage: store, billing: billing,
		events: pub, notify: notifier, log: log, opts: opts, wakeCh: make(chan struct{}, 1),
	}
}

// AttachService gives the worker access to the cached catalog.
func (w *Worker) AttachService(svc *service.Service) { w.svc = svc }

// Wake nudges an idle worker to look for new songs immediately.
func (w *Worker) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}

func (w *Worker) Run(ctx context.Context) {
	w.log.Info("worker started", "concurrency", w.opts.Concurrency, "lyrics", w.writer.Name(), "music", w.music.Name())
	done := make(chan struct{})
	for i := 0; i < w.opts.Concurrency; i++ {
		go func() {
			w.loop(ctx)
			done <- struct{}{}
		}()
	}
	for i := 0; i < w.opts.Concurrency; i++ {
		<-done
	}
}

func (w *Worker) loop(ctx context.Context) {
	for ctx.Err() == nil {
		song, err := w.repo.ClaimNext(ctx, 5*time.Minute)
		if errors.Is(err, domain.ErrNotFound) {
			select {
			case <-ctx.Done():
			case <-w.wakeCh:
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if err != nil {
			if ctx.Err() == nil {
				w.log.Error("claim song", "err", err)
				time.Sleep(2 * time.Second)
			}
			continue
		}
		w.process(ctx, song)
	}
}

func (w *Worker) process(ctx context.Context, song domain.Song) {
	log := w.log.With("song_id", song.ID)
	// Finish the step even during shutdown; the lease covers crashes.
	stepCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Minute)
	defer cancel()

	if time.Since(song.CreatedAt) > w.opts.Timeout {
		w.fail(stepCtx, song, "Генерация заняла слишком много времени. Попытка вернулась на баланс.", "timeout")
		return
	}

	var err error
	switch {
	case song.Lyrics == "":
		err = w.writeLyrics(stepCtx, &song)
		if err == nil {
			err = w.submit(stepCtx, &song)
		}
	case song.ProviderJobID == "":
		err = w.submit(stepCtx, &song)
	default:
		err = w.poll(stepCtx, song)
	}
	if err == nil {
		return
	}

	if perm, ok := music.IsPermanent(err); ok {
		log.Warn("song failed permanently", "err", err)
		w.fail(stepCtx, song, perm.Message+". Попытка вернулась на баланс.", err.Error())
		return
	}
	if errors.Is(err, lyrics.ErrRejected) {
		w.fail(stepCtx, song, "Не получилось написать текст по этому рассказу. Попробуйте описать человека иначе — попытка вернулась на баланс.", err.Error())
		return
	}

	attempt := song.Attempts + 1
	if attempt >= w.opts.MaxAttempts {
		log.Error("song failed after retries", "err", err, "attempts", attempt)
		w.fail(stepCtx, song, "Сервис генерации сейчас перегружен. Попытка вернулась на баланс — попробуйте чуть позже.", err.Error())
		return
	}
	backoff := time.Duration(math.Pow(2, float64(attempt))) * 5 * time.Second
	log.Warn("song step failed, will retry", "err", err, "attempt", attempt, "backoff", backoff)
	if rerr := w.repo.Reschedule(stepCtx, song.ID, time.Now().Add(backoff), true, ""); rerr != nil {
		log.Error("reschedule", "err", rerr)
	}
}

func (w *Worker) writeLyrics(ctx context.Context, song *domain.Song) error {
	catalog, err := w.svc.Catalog(ctx)
	if err != nil {
		return err
	}
	brief := service.BriefFor(*song, catalog)
	result, err := w.writer.Write(ctx, brief)
	if err != nil {
		return fmt.Errorf("write lyrics: %w", err)
	}
	song.Title, song.Lyrics = result.Title, result.Lyrics
	song.MusicPrompt = lyrics.MusicPrompt(brief)
	return w.repo.SaveLyrics(ctx, song.ID, song.Title, song.Lyrics, song.MusicPrompt)
}

func (w *Worker) submit(ctx context.Context, song *domain.Song) error {
	if song.MusicPrompt == "" {
		catalog, err := w.svc.Catalog(ctx)
		if err != nil {
			return err
		}
		song.MusicPrompt = lyrics.MusicPrompt(service.BriefFor(*song, catalog))
	}
	jobID, err := w.music.Submit(ctx, music.Request{
		IdempotencyKey: "napev-" + song.ID,
		Title:          song.Title,
		Lyrics:         song.Lyrics,
		Prompt:         song.MusicPrompt,
		DurationSec:    w.opts.SongDurationSec,
		Genre:          song.Genre,
		Mood:           song.Mood,
		Voice:          song.Voice,
	})
	if err != nil {
		return fmt.Errorf("submit music: %w", err)
	}
	song.ProviderJobID = jobID
	return w.repo.SaveSubmitted(ctx, song.ID, w.music.Name(), jobID, time.Now().Add(w.opts.PollInterval))
}

func (w *Worker) poll(ctx context.Context, song domain.Song) error {
	status, err := w.music.Status(ctx, song.ProviderJobID)
	if err != nil {
		return fmt.Errorf("poll music: %w", err)
	}
	switch status.State {
	case music.StatePending:
		return w.repo.Reschedule(ctx, song.ID, time.Now().Add(w.opts.PollInterval), false, "")
	case music.StateFailed:
		w.fail(ctx, song, "Не удалось записать песню. Попытка вернулась на баланс — попробуйте ещё раз.", "provider: "+status.Error)
		return nil
	}

	body, ext, err := w.music.Download(ctx, status.AudioURL)
	if err != nil {
		return fmt.Errorf("download audio: %w", err)
	}
	defer body.Close()

	sniff := &headerSniffer{}
	publicPath, size, err := w.storage.Save(ctx, song.ID+"."+ext, io.TeeReader(body, sniff))
	if err != nil {
		return fmt.Errorf("store audio: %w", err)
	}
	duration := status.DurationSec
	if ext == "wav" {
		duration = storage.WAVDuration(sniff.buf, size)
	}
	if err := w.repo.MarkReady(ctx, song.ID, publicPath, duration); err != nil {
		return err
	}
	if song.QuotaSource == domain.QuotaTest {
		w.log.Info("test song ready", "song_id", song.ID, "took", time.Since(song.CreatedAt).Round(time.Second))
		return nil
	}
	if err := w.billing.Commit(ctx, song.ID); err != nil {
		w.log.Warn("commit quota", "err", err, "song_id", song.ID)
	}
	w.notify.Send(notify.Notification{UserID: song.UserID, Kind: notify.KindSongReady, Ref: song.ID, Data: map[string]string{"title": song.Title}})
	w.events.Publish(events.Event{
		Type:   events.SongCompleted,
		UserID: song.UserID,
		Props: map[string]any{
			"song_id":     song.ID,
			"occasion":    song.Occasion,
			"genre":       song.Genre,
			"duration_ms": time.Since(song.CreatedAt).Milliseconds(),
			"provider":    w.music.Name(),
		},
	})
	w.log.Info("song ready", "song_id", song.ID, "took", time.Since(song.CreatedAt).Round(time.Second))
	return nil
}

func (w *Worker) fail(ctx context.Context, song domain.Song, userMessage, reason string) {
	if err := w.repo.MarkFailed(ctx, song.ID, userMessage); err != nil {
		w.log.Error("mark failed", "err", err, "song_id", song.ID)
		return
	}
	if song.QuotaSource == domain.QuotaTest {
		w.log.Warn("test song failed", "song_id", song.ID, "reason", truncate(reason, 300))
		return
	}
	for attempt := 0; attempt < 3; attempt++ {
		err := w.billing.Release(ctx, song.ID)
		if err == nil {
			break
		}
		w.log.Error("release quota", "err", err, "song_id", song.ID, "attempt", attempt+1)
		time.Sleep(time.Duration(attempt+1) * time.Second)
	}
	w.notify.Send(notify.Notification{UserID: song.UserID, Kind: notify.KindSongFailed, Ref: song.ID})
	w.events.Publish(events.Event{
		Type:   events.SongFailed,
		UserID: song.UserID,
		Props:  map[string]any{"song_id": song.ID, "occasion": song.Occasion, "reason": truncate(reason, 200)},
	})
}

func truncate(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// headerSniffer keeps the first bytes of the stream (enough for a WAV header).
type headerSniffer struct{ buf []byte }

func (h *headerSniffer) Write(p []byte) (int, error) {
	if room := 64 - len(h.buf); room > 0 {
		h.buf = append(h.buf, p[:min(room, len(p))]...)
	}
	return len(p), nil
}
