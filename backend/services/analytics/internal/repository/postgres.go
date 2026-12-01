// Package repository stores events and computes dashboard aggregates in SQL.
package repository

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"napev/services/analytics/internal/domain"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

func (r *Repository) Insert(ctx context.Context, events []domain.Event) error {
	rows := make([][]any, 0, len(events))
	for _, e := range events {
		props, err := json.Marshal(e.Props)
		if err != nil || string(props) == "null" {
			props = []byte("{}")
		}
		var userID any
		if e.UserID != "" {
			userID = e.UserID
		}
		rows = append(rows, []any{e.Type, userID, e.DeviceID, string(props), e.OccurredAt})
	}
	_, err := r.db.CopyFrom(ctx, pgx.Identifier{"events"},
		[]string{"type", "user_id", "device_id", "props", "occurred_at"}, pgx.CopyFromRows(rows))
	return err
}

// Totals are the raw numbers behind the KPI tiles for one window.
type Totals struct {
	NewUsers       int
	ActiveUsers    int
	SongsRequested int
	SongsReady     int
	SongsFailed    int
	PaidSongs      int
	RevenueKopecks int64
	Purchases      int
	PayingUsers    int
	AvgReadySec    float64
	QuotaBlocked   int
}

// Casts are guarded by event type: props of app events are client-controlled.
const totalsSelect = `
	count(*) FILTER (WHERE type = 'user.signed_up'),
	count(DISTINCT user_id),
	count(*) FILTER (WHERE type = 'song.requested'),
	count(*) FILTER (WHERE type = 'song.completed'),
	count(*) FILTER (WHERE type = 'song.failed'),
	count(*) FILTER (WHERE type = 'song.requested' AND props->>'source' = 'paid'),
	COALESCE(sum(CASE WHEN type = 'purchase.paid' THEN (props->>'amount_kopecks')::bigint END), 0),
	count(*) FILTER (WHERE type = 'purchase.paid'),
	count(DISTINCT user_id) FILTER (WHERE type = 'purchase.paid'),
	COALESCE(avg(CASE WHEN type = 'song.completed' THEN (props->>'duration_ms')::bigint END), 0) / 1000.0,
	count(*) FILTER (WHERE type = 'quota.exceeded')`

func (r *Repository) Totals(ctx context.Context, from, to time.Time) (Totals, error) {
	var t Totals
	err := r.db.QueryRow(ctx, `SELECT `+totalsSelect+` FROM events WHERE occurred_at >= $1 AND occurred_at < $2`, from, to).
		Scan(&t.NewUsers, &t.ActiveUsers, &t.SongsRequested, &t.SongsReady, &t.SongsFailed, &t.PaidSongs,
			&t.RevenueKopecks, &t.Purchases, &t.PayingUsers, &t.AvgReadySec, &t.QuotaBlocked)
	return t, err
}

func (r *Repository) Series(ctx context.Context, from, to time.Time, tz string) ([]domain.DayPoint, error) {
	rows, err := r.db.Query(ctx, `
		WITH days AS (
			SELECT generate_series(
				($1::timestamptz AT TIME ZONE $3)::date,
				(($2::timestamptz - interval '1 second') AT TIME ZONE $3)::date,
				interval '1 day')::date AS day
		), agg AS (
			SELECT (occurred_at AT TIME ZONE $3)::date AS day,
				count(*) FILTER (WHERE type = 'user.signed_up') AS new_users,
				count(DISTINCT user_id) AS active_users,
				count(*) FILTER (WHERE type = 'song.requested') AS songs,
				count(*) FILTER (WHERE type = 'song.completed') AS songs_ready,
				count(*) FILTER (WHERE type = 'song.failed') AS songs_failed,
				count(*) FILTER (WHERE type = 'song.requested' AND props->>'source' = 'free') AS free_songs,
				count(*) FILTER (WHERE type = 'song.requested' AND props->>'source' = 'paid') AS paid_songs,
				COALESCE(sum(CASE WHEN type = 'purchase.paid' THEN (props->>'amount_kopecks')::bigint END), 0) AS revenue,
				count(*) FILTER (WHERE type = 'purchase.paid') AS purchases
			FROM events
			WHERE occurred_at >= $1 AND occurred_at < $2
			GROUP BY 1
		)
		SELECT to_char(days.day, 'YYYY-MM-DD'),
			COALESCE(new_users, 0), COALESCE(active_users, 0), COALESCE(songs, 0), COALESCE(songs_ready, 0),
			COALESCE(songs_failed, 0), COALESCE(free_songs, 0), COALESCE(paid_songs, 0), COALESCE(revenue, 0),
			COALESCE(purchases, 0)
		FROM days LEFT JOIN agg USING (day)
		ORDER BY days.day`, from, to, tz)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.DayPoint{}
	for rows.Next() {
		var p domain.DayPoint
		var revenue int64
		if err := rows.Scan(&p.Date, &p.NewUsers, &p.ActiveUsers, &p.Songs, &p.SongsReady, &p.SongsFailed,
			&p.FreeSongs, &p.PaidSongs, &revenue, &p.Purchases); err != nil {
			return nil, err
		}
		p.RevenueRub = float64(revenue) / 100
		out = append(out, p)
	}
	return out, rows.Err()
}

// Breakdown counts events of one type by a props key.
func (r *Repository) Breakdown(ctx context.Context, from, to time.Time, eventType, propKey string) ([]domain.Bucket, error) {
	rows, err := r.db.Query(ctx, `
		SELECT COALESCE(NULLIF(props->>$4, ''), 'unknown') AS key, count(*)
		FROM events WHERE type = $3 AND occurred_at >= $1 AND occurred_at < $2
		GROUP BY 1 ORDER BY 2 DESC, 1 LIMIT 24`, from, to, eventType, propKey)
	if err != nil {
		return nil, err
	}
	return scanBuckets(rows)
}

func (r *Repository) HourOfDay(ctx context.Context, from, to time.Time, tz string) ([]domain.Bucket, error) {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(h, 'FM00'), COALESCE(c, 0) FROM generate_series(0, 23) AS h
		LEFT JOIN (
			SELECT extract(hour FROM occurred_at AT TIME ZONE $3)::int AS hour, count(*) AS c
			FROM events WHERE type = 'song.requested' AND occurred_at >= $1 AND occurred_at < $2
			GROUP BY 1
		) s ON s.hour = h
		ORDER BY h`, from, to, tz)
	if err != nil {
		return nil, err
	}
	return scanBuckets(rows)
}

func scanBuckets(rows pgx.Rows) ([]domain.Bucket, error) {
	defer rows.Close()
	out := []domain.Bucket{}
	for rows.Next() {
		var b domain.Bucket
		if err := rows.Scan(&b.Key, &b.Count); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

type FunnelCounts struct {
	Opened, Onboarded, SignedUp, Created, Paid int
}

// Funnel counts unique devices before sign-in; after sign-in it follows the cohort
// of people who signed up in the period, so every step is a subset of the previous one.
func (r *Repository) Funnel(ctx context.Context, from, to time.Time) (FunnelCounts, error) {
	var f FunnelCounts
	err := r.db.QueryRow(ctx, `
		WITH cohort AS (
			SELECT DISTINCT user_id FROM events
			WHERE type = 'user.signed_up' AND user_id IS NOT NULL AND occurred_at >= $1 AND occurred_at < $2
		)
		SELECT
			(SELECT count(DISTINCT COALESCE(NULLIF(device_id, ''), user_id::text)) FROM events
			 WHERE type = 'app.opened' AND occurred_at >= $1 AND occurred_at < $2),
			(SELECT count(DISTINCT COALESCE(NULLIF(device_id, ''), user_id::text)) FROM events
			 WHERE type IN ('onboarding.completed', 'onboarding.skipped') AND occurred_at >= $1 AND occurred_at < $2),
			(SELECT count(*) FROM cohort),
			(SELECT count(DISTINCT e.user_id) FROM events e JOIN cohort c USING (user_id)
			 WHERE e.type = 'song.requested' AND e.occurred_at >= $1),
			(SELECT count(DISTINCT e.user_id) FROM events e JOIN cohort c USING (user_id)
			 WHERE e.type = 'purchase.paid' AND e.occurred_at >= $1)`, from, to).
		Scan(&f.Opened, &f.Onboarded, &f.SignedUp, &f.Created, &f.Paid)
	return f, err
}
