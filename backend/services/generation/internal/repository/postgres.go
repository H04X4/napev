// Package repository persists the catalog and songs, and hands work to the worker.
package repository

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"napev/pkg/postgres"
	"napev/services/generation/internal/domain"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// --- catalog --------------------------------------------------------------

const catalogColumns = `id, kind, slug, title, subtitle, emoji, prompt_hint, color_from, color_to, sort, active, updated_at`

func scanItem(row pgx.Row) (domain.CatalogItem, error) {
	var c domain.CatalogItem
	err := row.Scan(&c.ID, &c.Kind, &c.Slug, &c.Title, &c.Subtitle, &c.Emoji, &c.PromptHint, &c.ColorFrom, &c.ColorTo, &c.Sort, &c.Active, &c.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, domain.ErrNotFound
	}
	return c, err
}

func (r *Repository) CatalogItems(ctx context.Context, onlyActive bool) ([]domain.CatalogItem, error) {
	q := `SELECT ` + catalogColumns + ` FROM catalog_items`
	if onlyActive {
		q += ` WHERE active`
	}
	rows, err := r.db.Query(ctx, q+` ORDER BY kind, sort, title`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []domain.CatalogItem{}
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *Repository) CreateCatalogItem(ctx context.Context, c domain.CatalogItem) (domain.CatalogItem, error) {
	item, err := scanItem(r.db.QueryRow(ctx,
		`INSERT INTO catalog_items (kind, slug, title, subtitle, emoji, prompt_hint, color_from, color_to, sort, active)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) RETURNING `+catalogColumns,
		c.Kind, c.Slug, c.Title, c.Subtitle, c.Emoji, c.PromptHint, c.ColorFrom, c.ColorTo, c.Sort, c.Active))
	if postgres.IsUniqueViolation(err) {
		return item, domain.ErrDuplicateSlug
	}
	return item, err
}

func (r *Repository) UpdateCatalogItem(ctx context.Context, c domain.CatalogItem) (domain.CatalogItem, error) {
	item, err := scanItem(r.db.QueryRow(ctx,
		`UPDATE catalog_items SET slug = $2, title = $3, subtitle = $4, emoji = $5, prompt_hint = $6,
			color_from = $7, color_to = $8, sort = $9, active = $10, updated_at = now()
		 WHERE id = $1 RETURNING `+catalogColumns,
		c.ID, c.Slug, c.Title, c.Subtitle, c.Emoji, c.PromptHint, c.ColorFrom, c.ColorTo, c.Sort, c.Active))
	if postgres.IsUniqueViolation(err) {
		return item, domain.ErrDuplicateSlug
	}
	return item, err
}

func (r *Repository) DeleteCatalogItem(ctx context.Context, itemID string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM catalog_items WHERE id = $1`, itemID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}

// --- songs ----------------------------------------------------------------

const songColumns = `id, user_id, status, occasion, recipient_name, relation, details, genre, voice, mood,
	lyrics_source, title, lyrics, music_prompt, provider, provider_job_id, audio_path, duration_sec,
	color_from, color_to, quota_source, error, is_favorite, attempts, created_at, updated_at, completed_at`

func scanSong(row pgx.Row) (domain.Song, error) {
	var s domain.Song
	err := row.Scan(&s.ID, &s.UserID, &s.Status, &s.Occasion, &s.RecipientName, &s.Relation, &s.Details,
		&s.Genre, &s.Voice, &s.Mood, &s.LyricsSource, &s.Title, &s.Lyrics, &s.MusicPrompt, &s.Provider,
		&s.ProviderJobID, &s.AudioPath, &s.DurationSec, &s.ColorFrom, &s.ColorTo, &s.QuotaSource, &s.Error,
		&s.IsFavorite, &s.Attempts, &s.CreatedAt, &s.UpdatedAt, &s.CompletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return s, domain.ErrNotFound
	}
	s.AudioURL = s.AudioPath
	return s, err
}

func (r *Repository) CountActive(ctx context.Context, userID string) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT count(*) FROM songs WHERE user_id = $1 AND deleted_at IS NULL
		 AND status IN ('queued', 'writing_lyrics', 'composing')`, userID).Scan(&n)
	return n, err
}

func (r *Repository) InsertSong(ctx context.Context, s domain.Song) (domain.Song, error) {
	return scanSong(r.db.QueryRow(ctx,
		`INSERT INTO songs (id, user_id, status, occasion, recipient_name, relation, details, genre, voice, mood,
			lyrics_source, title, lyrics, music_prompt, color_from, color_to, quota_source)
		 VALUES ($1, $2, 'queued', $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)
		 RETURNING `+songColumns,
		s.ID, s.UserID, s.Occasion, s.RecipientName, s.Relation, s.Details, s.Genre, s.Voice, s.Mood,
		s.LyricsSource, s.Title, s.Lyrics, s.MusicPrompt, s.ColorFrom, s.ColorTo, s.QuotaSource))
}

func (r *Repository) Song(ctx context.Context, userID, songID string) (domain.Song, error) {
	return scanSong(r.db.QueryRow(ctx,
		`SELECT `+songColumns+` FROM songs WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`, songID, userID))
}

// Cursor encodes the position after the last song of a page.
func encodeCursor(t time.Time, songID string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(t.UnixMicro(), 10) + "|" + songID))
}

func decodeCursor(cursor string) (time.Time, string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return time.Time{}, "", err
	}
	micros, songID, ok := strings.Cut(string(raw), "|")
	if !ok {
		return time.Time{}, "", fmt.Errorf("bad cursor")
	}
	us, err := strconv.ParseInt(micros, 10, 64)
	return time.UnixMicro(us), songID, err
}

func (r *Repository) ListSongs(ctx context.Context, userID string, limit int, cursor string) ([]domain.Song, string, error) {
	args := []any{userID, limit + 1}
	where := `user_id = $1 AND deleted_at IS NULL`
	if cursor != "" {
		t, songID, err := decodeCursor(cursor)
		if err != nil {
			return nil, "", domain.Invalid("Некорректный курсор")
		}
		where += ` AND (created_at, id) < ($3, $4)`
		args = append(args, t, songID)
	}
	rows, err := r.db.Query(ctx,
		`SELECT `+songColumns+` FROM songs WHERE `+where+` ORDER BY created_at DESC, id DESC LIMIT $2`, args...)
	if err != nil {
		return nil, "", err
	}
	defer rows.Close()
	songs := []domain.Song{}
	for rows.Next() {
		s, err := scanSong(rows)
		if err != nil {
			return nil, "", err
		}
		songs = append(songs, s)
	}
	if err := rows.Err(); err != nil {
		return nil, "", err
	}
	next := ""
	if len(songs) > limit {
		songs = songs[:limit]
		last := songs[len(songs)-1]
		next = encodeCursor(last.CreatedAt, last.ID)
	}
	return songs, next, nil
}

func (r *Repository) UpdateSong(ctx context.Context, userID, songID string, favorite *bool, title *string) (domain.Song, error) {
	return scanSong(r.db.QueryRow(ctx,
		`UPDATE songs SET is_favorite = COALESCE($3, is_favorite), title = COALESCE($4, title), updated_at = now()
		 WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL RETURNING `+songColumns,
		songID, userID, favorite, title))
}

// DeleteSong removes a finished song and returns its audio file to delete.
func (r *Repository) DeleteSong(ctx context.Context, userID, songID string) (string, error) {
	var status domain.Status
	err := r.db.QueryRow(ctx,
		`SELECT status FROM songs WHERE id = $1 AND user_id = $2 AND deleted_at IS NULL`, songID, userID).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", domain.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if status.Active() {
		return "", domain.ErrStillWorking
	}
	// Deleted for real: the song holds a name, a story and lyrics.
	var audioPath string
	err = r.db.QueryRow(ctx, `DELETE FROM songs WHERE id = $1 RETURNING audio_path`, songID).Scan(&audioPath)
	return audioPath, err
}

// EraseUserSongs removes every song of a deleted account and returns their audio files.
func (r *Repository) EraseUserSongs(ctx context.Context, userID string) ([]string, error) {
	rows, err := r.db.Query(ctx, `DELETE FROM songs WHERE user_id = $1 RETURNING audio_path`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var paths []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, rows.Err()
}

// --- worker ---------------------------------------------------------------

// ClaimNext leases the next song that is due, so parallel workers and replicas never
// process the same song. A crashed worker's lease simply expires.
func (r *Repository) ClaimNext(ctx context.Context, lease time.Duration) (domain.Song, error) {
	return scanSong(r.db.QueryRow(ctx,
		`UPDATE songs SET
			locked_until = now() + $1::interval,
			status = CASE
				WHEN status = 'queued' AND lyrics = '' THEN 'writing_lyrics'
				WHEN status = 'queued' THEN 'composing'
				ELSE status END,
			updated_at = now()
		 WHERE id = (
			SELECT id FROM songs
			WHERE status IN ('queued', 'writing_lyrics', 'composing')
			  AND next_run_at <= now()
			  AND (locked_until IS NULL OR locked_until < now())
			ORDER BY next_run_at
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		 ) RETURNING `+songColumns,
		fmt.Sprintf("%d milliseconds", lease.Milliseconds())))
}

func (r *Repository) SaveLyrics(ctx context.Context, songID, title, lyrics, prompt string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE songs SET title = $2, lyrics = $3, music_prompt = $4, status = 'composing', updated_at = now()
		 WHERE id = $1`, songID, title, lyrics, prompt)
	return err
}

func (r *Repository) SaveSubmitted(ctx context.Context, songID, provider, jobID string, nextRun time.Time) error {
	_, err := r.db.Exec(ctx,
		`UPDATE songs SET provider = $2, provider_job_id = $3, next_run_at = $4, attempts = 0,
			locked_until = NULL, updated_at = now()
		 WHERE id = $1`, songID, provider, jobID, nextRun)
	return err
}

// Reschedule releases the lease and tries again later; failed=true counts an attempt.
func (r *Repository) Reschedule(ctx context.Context, songID string, nextRun time.Time, failed bool, lastErr string) error {
	inc := 0
	if failed {
		inc = 1
	}
	_, err := r.db.Exec(ctx,
		`UPDATE songs SET next_run_at = $2, attempts = attempts + $3, error = $4, locked_until = NULL, updated_at = now()
		 WHERE id = $1`, songID, nextRun, inc, lastErr)
	return err
}

func (r *Repository) MarkReady(ctx context.Context, songID, audioPath string, durationSec int) error {
	_, err := r.db.Exec(ctx,
		`UPDATE songs SET status = 'ready', audio_path = $2, duration_sec = $3, error = '',
			locked_until = NULL, completed_at = now(), updated_at = now()
		 WHERE id = $1`, songID, audioPath, durationSec)
	return err
}

func (r *Repository) MarkFailed(ctx context.Context, songID, message string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE songs SET status = 'failed', error = $2, locked_until = NULL, completed_at = now(), updated_at = now()
		 WHERE id = $1`, songID, message)
	return err
}

// --- admin ----------------------------------------------------------------

type QueueStats struct {
	Queued        int `json:"queued"`
	WritingLyrics int `json:"writing_lyrics"`
	Composing     int `json:"composing"`
	ReadyToday    int `json:"ready_today"`
	FailedToday   int `json:"failed_today"`
}

func (r *Repository) QueueStats(ctx context.Context) (QueueStats, error) {
	var q QueueStats
	err := r.db.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE status = 'queued'),
		count(*) FILTER (WHERE status = 'writing_lyrics'),
		count(*) FILTER (WHERE status = 'composing'),
		count(*) FILTER (WHERE status = 'ready' AND completed_at > now() - interval '24 hours'),
		count(*) FILTER (WHERE status = 'failed' AND completed_at > now() - interval '24 hours')
		FROM songs WHERE created_at > now() - interval '7 days'`).
		Scan(&q.Queued, &q.WritingLyrics, &q.Composing, &q.ReadyToday, &q.FailedToday)
	return q, err
}

type AdminSong struct {
	domain.Song
	UserID string `json:"user_id"`
}

func (r *Repository) RecentSongs(ctx context.Context, limit int, status string) ([]AdminSong, error) {
	args := []any{limit}
	where := ""
	switch status {
	case "":
	case "active":
		where = `WHERE status IN ('queued', 'writing_lyrics', 'composing')`
	default:
		where = `WHERE status = $2`
		args = append(args, status)
	}
	rows, err := r.db.Query(ctx, `SELECT `+songColumns+` FROM songs `+where+` ORDER BY created_at DESC LIMIT $1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AdminSong{}
	for rows.Next() {
		s, err := scanSong(rows)
		if err != nil {
			return nil, err
		}
		// The admin panel is analytics only: personal content stays with the person.
		s.Lyrics, s.Details, s.RecipientName, s.Relation, s.Title = "", "", "", "", ""
		out = append(out, AdminSong{Song: s, UserID: s.UserID})
	}
	return out, rows.Err()
}
