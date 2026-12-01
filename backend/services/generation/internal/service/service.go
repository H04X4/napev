// Package service implements song requests, the library and catalog management.
package service

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"napev/pkg/events"
	"napev/pkg/id"
	"napev/services/generation/internal/clients"
	"napev/services/generation/internal/domain"
	"napev/services/generation/internal/lyrics"
	"napev/services/generation/internal/repository"
	"napev/services/generation/internal/storage"
)

type Service struct {
	repo      *repository.Repository
	store     storage.Storage
	billing   *clients.Billing
	events    events.Publisher
	log       *slog.Logger
	maxActive int
	wake      func()

	mu          sync.Mutex
	catalog     domain.Catalog
	catalogTime time.Time
}

func New(repo *repository.Repository, store storage.Storage, billing *clients.Billing, pub events.Publisher, log *slog.Logger,
	maxActive int, wake func()) *Service {
	return &Service{repo: repo, store: store, billing: billing, events: pub, log: log, maxActive: maxActive, wake: wake}
}

// Catalog returns active items, cached briefly (admin edits invalidate the cache).
func (s *Service) Catalog(ctx context.Context) (domain.Catalog, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.catalogTime) < 30*time.Second {
		return s.catalog, nil
	}
	items, err := s.repo.CatalogItems(ctx, true)
	if err != nil {
		return domain.Catalog{}, err
	}
	s.catalog = group(items)
	s.catalogTime = time.Now()
	return s.catalog, nil
}

func (s *Service) invalidateCatalog() {
	s.mu.Lock()
	s.catalogTime = time.Time{}
	s.mu.Unlock()
}

func group(items []domain.CatalogItem) domain.Catalog {
	c := domain.Catalog{Occasions: []domain.CatalogItem{}, Genres: []domain.CatalogItem{}, Voices: []domain.CatalogItem{}, Moods: []domain.CatalogItem{}}
	for _, item := range items {
		switch item.Kind {
		case domain.KindOccasion:
			c.Occasions = append(c.Occasions, item)
		case domain.KindGenre:
			c.Genres = append(c.Genres, item)
		case domain.KindVoice:
			c.Voices = append(c.Voices, item)
		case domain.KindMood:
			c.Moods = append(c.Moods, item)
		}
	}
	return c
}

// BriefFor builds the lyric writer's brief from a song and the catalog.
func BriefFor(song domain.Song, catalog domain.Catalog) lyrics.Brief {
	occasion, _ := catalog.Find(domain.KindOccasion, song.Occasion)
	genre, _ := catalog.Find(domain.KindGenre, song.Genre)
	mood, _ := catalog.Find(domain.KindMood, song.Mood)
	return lyrics.Brief{
		OccasionSlug:  song.Occasion,
		Occasion:      occasion.Title,
		OccasionHint:  occasion.PromptHint,
		RecipientName: song.RecipientName,
		Relation:      song.Relation,
		Details:       song.Details,
		Genre:         genre.Title,
		GenreHint:     genre.PromptHint,
		Voice:         song.Voice,
		Mood:          mood.Title,
		MoodHint:      mood.PromptHint,
	}
}

// CreateSong validates the request, takes quota and queues the song.
func (s *Service) CreateSong(ctx context.Context, userID string, req domain.CreateSong) (domain.Song, error) {
	return s.createSong(ctx, userID, req, false)
}

// CreateTestSong runs the real pipeline for the admin without touching quotas or analytics.
func (s *Service) CreateTestSong(ctx context.Context, adminID string, req domain.CreateSong) (domain.Song, error) {
	if req.Occasion == "" {
		req.Occasion = "birthday"
	}
	if req.Genre == "" {
		req.Genre = "pop"
	}
	if req.Voice == "" {
		req.Voice = "female"
	}
	if req.Mood == "" {
		req.Mood = "joyful"
	}
	if req.RecipientName == "" {
		req.RecipientName = "Анна"
	}
	return s.createSong(ctx, adminID, req, true)
}

// TestSong returns a test song with its lyrics; only the admin who created it can see it.
func (s *Service) TestSong(ctx context.Context, adminID, songID string) (domain.Song, error) {
	return s.repo.Song(ctx, adminID, songID)
}

func (s *Service) createSong(ctx context.Context, userID string, req domain.CreateSong, test bool) (domain.Song, error) {
	req.Normalize()
	catalog, err := s.Catalog(ctx)
	if err != nil {
		return domain.Song{}, err
	}
	if err := req.Validate(catalog); err != nil {
		return domain.Song{}, err
	}

	active, err := s.repo.CountActive(ctx, userID)
	if err != nil {
		return domain.Song{}, err
	}
	if active >= s.maxActive {
		return domain.Song{}, domain.ErrTooManyActive
	}

	songID := id.New()
	source := domain.QuotaTest
	if !test {
		source, err = s.billing.Reserve(ctx, userID, songID)
		if err != nil {
			return domain.Song{}, err
		}
	}

	occasion, _ := catalog.Find(domain.KindOccasion, req.Occasion)
	song := domain.Song{
		ID:            songID,
		UserID:        userID,
		Occasion:      req.Occasion,
		RecipientName: req.RecipientName,
		Relation:      req.Relation,
		Details:       req.Details,
		Genre:         req.Genre,
		Voice:         req.Voice,
		Mood:          req.Mood,
		LyricsSource:  "ai",
		ColorFrom:     occasion.ColorFrom,
		ColorTo:       occasion.ColorTo,
		QuotaSource:   source,
	}
	brief := BriefFor(song, catalog)
	song.Title = lyrics.TemplateTitle(brief)
	if req.CustomLyrics != "" {
		song.LyricsSource = "user"
		song.Lyrics = req.CustomLyrics
		song.MusicPrompt = lyrics.MusicPrompt(brief)
	}

	created, err := s.repo.InsertSong(ctx, song)
	if err != nil {
		if test {
			return domain.Song{}, err
		}
		if relErr := s.billing.Release(context.WithoutCancel(ctx), songID); relErr != nil {
			s.log.Error("release quota after failed insert", "err", relErr, "song_id", songID)
		}
		return domain.Song{}, err
	}

	if test {
		s.wake()
		return created, nil
	}
	s.events.Publish(events.Event{
		Type:   events.SongRequested,
		UserID: userID,
		Props: map[string]any{
			"song_id":       created.ID,
			"occasion":      created.Occasion,
			"genre":         created.Genre,
			"voice":         created.Voice,
			"mood":          created.Mood,
			"source":        source,
			"lyrics_source": created.LyricsSource,
		},
	})
	s.wake()
	return created, nil
}

func (s *Service) Song(ctx context.Context, userID, songID string) (domain.Song, error) {
	return s.repo.Song(ctx, userID, songID)
}

func (s *Service) Songs(ctx context.Context, userID string, limit int, cursor string) ([]domain.Song, string, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	return s.repo.ListSongs(ctx, userID, limit, cursor)
}

type UpdateSong struct {
	IsFavorite *bool   `json:"is_favorite"`
	Title      *string `json:"title"`
}

func (s *Service) UpdateSong(ctx context.Context, userID, songID string, req UpdateSong) (domain.Song, error) {
	if req.Title != nil {
		t := strings.TrimSpace(*req.Title)
		if t == "" || utf8.RuneCountInString(t) > 80 {
			return domain.Song{}, domain.Invalid("Название: от 1 до 80 символов")
		}
		req.Title = &t
	}
	return s.repo.UpdateSong(ctx, userID, songID, req.IsFavorite, req.Title)
}

func (s *Service) DeleteSong(ctx context.Context, userID, songID string) error {
	audioPath, err := s.repo.DeleteSong(ctx, userID, songID)
	if err != nil {
		return err
	}
	if audioPath != "" {
		if err := s.store.Delete(ctx, audioPath); err != nil {
			s.log.Error("delete audio", "err", err, "path", audioPath)
		}
	}
	return nil
}

// EraseUser deletes all songs of a deleted account: names, stories, lyrics and audio.
func (s *Service) EraseUser(ctx context.Context, userID string) (int, error) {
	paths, err := s.repo.EraseUserSongs(ctx, userID)
	if err != nil {
		return 0, err
	}
	for _, p := range paths {
		if err := s.store.Delete(ctx, p); err != nil {
			s.log.Error("erase audio", "err", err, "path", p)
		}
	}
	return len(paths), nil
}

// --- admin ----------------------------------------------------------------

func (s *Service) AdminCatalog(ctx context.Context) (domain.Catalog, error) {
	items, err := s.repo.CatalogItems(ctx, false)
	if err != nil {
		return domain.Catalog{}, err
	}
	return group(items), nil
}

func (s *Service) CreateCatalogItem(ctx context.Context, item domain.CatalogItem) (domain.CatalogItem, error) {
	item.Normalize()
	if err := item.Validate(); err != nil {
		return domain.CatalogItem{}, err
	}
	created, err := s.repo.CreateCatalogItem(ctx, item)
	if err == nil {
		s.invalidateCatalog()
	}
	return created, err
}

func (s *Service) UpdateCatalogItem(ctx context.Context, item domain.CatalogItem) (domain.CatalogItem, error) {
	item.Normalize()
	if err := item.Validate(); err != nil {
		return domain.CatalogItem{}, err
	}
	updated, err := s.repo.UpdateCatalogItem(ctx, item)
	if err == nil {
		s.invalidateCatalog()
	}
	return updated, err
}

func (s *Service) DeleteCatalogItem(ctx context.Context, itemID string) error {
	err := s.repo.DeleteCatalogItem(ctx, itemID)
	if err == nil {
		s.invalidateCatalog()
	}
	return err
}

type AdminSongs struct {
	Queue repository.QueueStats  `json:"queue"`
	Items []repository.AdminSong `json:"items"`
}

func (s *Service) AdminSongs(ctx context.Context, limit int, status string) (AdminSongs, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if status != "" && status != "active" && !domain.Status(status).Active() && status != string(domain.StatusReady) && status != string(domain.StatusFailed) {
		return AdminSongs{}, domain.Invalid("Неизвестный статус")
	}
	queue, err := s.repo.QueueStats(ctx)
	if err != nil {
		return AdminSongs{}, err
	}
	items, err := s.repo.RecentSongs(ctx, limit, status)
	if err != nil {
		return AdminSongs{}, err
	}
	return AdminSongs{Queue: queue, Items: items}, nil
}
