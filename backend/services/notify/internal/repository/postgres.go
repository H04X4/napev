// Package repository stores inboxes, broadcasts and subscribers.
package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"napev/pkg/id"
	"napev/services/notify/internal/domain"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// Touch records that the person opened the app.
func (r *Repository) Touch(ctx context.Context, userID string) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO subscribers (user_id) VALUES ($1)
		 ON CONFLICT (user_id) DO UPDATE SET last_seen_at = now()`, userID)
	return err
}

func (r *Repository) SetPush(ctx context.Context, userID string, enabled bool, appVersion string) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO subscribers (user_id, push_enabled, app_version) VALUES ($1, $2, $3)
		 ON CONFLICT (user_id) DO UPDATE SET push_enabled = $2, app_version = $3, last_seen_at = now()`,
		userID, enabled, appVersion)
	return err
}

// Add stores an automatic notification; a repeat of the same event is ignored.
func (r *Repository) Add(ctx context.Context, n domain.Notification) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO notifications (id, user_id, kind, title, body, action, ref)
		 VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
		id.New(), n.UserID, n.Kind, n.Title, n.Body, n.Action, n.Ref)
	return err
}

// Inbox copies due broadcasts into the person's inbox (those from the last two weeks,
// sent after they started using the app, with a day of grace for a fresh install), returns the latest notifications
// and marks them delivered. Notifications delivered for the first time come back as New.
func (r *Repository) Inbox(ctx context.Context, userID string, limit int) ([]domain.Notification, int, error) {
	var (
		items  []domain.Notification
		unread int
	)
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx,
			`INSERT INTO notifications (id, user_id, kind, title, body, action, broadcast_id, created_at)
			 SELECT gen_random_uuid(), s.user_id, 'broadcast', b.title, b.body, b.action, b.id, b.created_at
			 FROM broadcasts b JOIN subscribers s ON s.user_id = $1
			 WHERE b.created_at >= s.first_seen_at - interval '1 day' AND b.created_at > now() - interval '14 days'
			 ON CONFLICT DO NOTHING`, userID); err != nil {
			return err
		}
		rows, err := tx.Query(ctx,
			`UPDATE notifications n SET delivered_at = COALESCE(n.delivered_at, now())
			 FROM (SELECT id FROM notifications WHERE user_id = $1 ORDER BY created_at DESC LIMIT $2) latest
			 WHERE n.id = latest.id
			 RETURNING n.id, n.kind, n.title, n.body, n.action, n.created_at, n.read_at,
			           n.delivered_at = now()`, userID, limit)
		if err != nil {
			return err
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Notification, error) {
			var n domain.Notification
			err := row.Scan(&n.ID, &n.Kind, &n.Title, &n.Body, &n.Action, &n.CreatedAt, &n.ReadAt, &n.New)
			return n, err
		})
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`, userID).Scan(&unread)
	})
	return items, unread, err
}

// MarkRead marks the given notifications (or all when ids is empty) as read.
func (r *Repository) MarkRead(ctx context.Context, userID string, ids []string) error {
	if len(ids) == 0 {
		_, err := r.db.Exec(ctx, `UPDATE notifications SET read_at = now() WHERE user_id = $1 AND read_at IS NULL`, userID)
		return err
	}
	_, err := r.db.Exec(ctx,
		`UPDATE notifications SET read_at = now() WHERE user_id = $1 AND id = ANY($2::uuid[]) AND read_at IS NULL`, userID, ids)
	return err
}

func (r *Repository) EraseUser(ctx context.Context, userID string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM notifications WHERE user_id = $1`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM subscribers WHERE user_id = $1`, userID)
		return err
	})
}

// --- admin ----------------------------------------------------------------

func (r *Repository) Audience(ctx context.Context) (domain.Audience, error) {
	var a domain.Audience
	err := r.db.QueryRow(ctx,
		`SELECT count(*), count(*) FILTER (WHERE push_enabled), count(*) FILTER (WHERE last_seen_at > now() - interval '7 days')
		 FROM subscribers`).Scan(&a.Subscribers, &a.PushEnabled, &a.Active7d)
	return a, err
}

func (r *Repository) CreateBroadcast(ctx context.Context, b domain.Broadcast) (domain.Broadcast, error) {
	err := r.db.QueryRow(ctx,
		`INSERT INTO broadcasts (id, title, body, action, audience, created_by)
		 VALUES ($1, $2, $3, $4, (SELECT count(*) FROM subscribers), $5)
		 RETURNING audience, created_at`,
		b.ID, b.Title, b.Body, b.Action, b.CreatedBy).Scan(&b.Audience, &b.CreatedAt)
	return b, err
}

func (r *Repository) Broadcasts(ctx context.Context, limit int) ([]domain.Broadcast, error) {
	rows, err := r.db.Query(ctx,
		`SELECT b.id, b.title, b.body, b.action, b.audience, b.created_at,
		        count(n.id) FILTER (WHERE n.delivered_at IS NOT NULL), count(n.id) FILTER (WHERE n.read_at IS NOT NULL)
		 FROM broadcasts b LEFT JOIN notifications n ON n.broadcast_id = b.id
		 GROUP BY b.id ORDER BY b.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Broadcast, error) {
		var b domain.Broadcast
		err := row.Scan(&b.ID, &b.Title, &b.Body, &b.Action, &b.Audience, &b.CreatedAt, &b.Delivered, &b.Opened)
		return b, err
	})
}

func (r *Repository) DeleteBroadcast(ctx context.Context, broadcastID string) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM broadcasts WHERE id = $1`, broadcastID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}

// KindStats counts automatic notifications created since the given moment.
func (r *Repository) KindStats(ctx context.Context, since time.Time) ([]domain.KindStats, error) {
	rows, err := r.db.Query(ctx,
		`SELECT kind, count(*), count(*) FILTER (WHERE read_at IS NOT NULL)
		 FROM notifications WHERE broadcast_id IS NULL AND created_at >= $1
		 GROUP BY kind ORDER BY kind`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.KindStats, error) {
		var k domain.KindStats
		err := row.Scan(&k.Kind, &k.Sent, &k.Opened)
		return k, err
	})
}
