// Package repository persists billing state. Every operation that moves credits
// runs in a single transaction so balances can't drift.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"napev/pkg/id"
	"napev/pkg/postgres"
	"napev/services/billing/internal/domain"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

// --- settings -------------------------------------------------------------

const settingsColumns = `free_daily_limit, timezone, updated_at, yoomoney_account_id, yoomoney_client_id,
	yoomoney_client_secret, yoomoney_access_token, yoomoney_notification_secret`

func scanSettings(row pgx.Row) (domain.Settings, error) {
	var s domain.Settings
	err := row.Scan(&s.FreeDailyLimit, &s.Timezone, &s.UpdatedAt, &s.YooMoneyAccountID, &s.YooMoneyClientID,
		&s.YooMoneyClientSecret, &s.YooMoneyAccessToken, &s.YooMoneyNotificationSecret)
	return s, err
}

func (r *Repository) Settings(ctx context.Context) (domain.Settings, error) {
	return scanSettings(r.db.QueryRow(ctx, `SELECT `+settingsColumns+` FROM settings WHERE id = 1`))
}

func (r *Repository) UpdateSettings(ctx context.Context, s domain.Settings) (domain.Settings, error) {
	return scanSettings(r.db.QueryRow(ctx,
		`UPDATE settings SET free_daily_limit = $1, timezone = $2, updated_at = now() WHERE id = 1
		 RETURNING `+settingsColumns,
		s.FreeDailyLimit, s.Timezone))
}

// SaveYooMoneyKeys writes the fields that are set; secrets must already be sealed.
func (r *Repository) SaveYooMoneyKeys(ctx context.Context, k domain.YooMoneyKeysUpdate) error {
	_, err := r.db.Exec(ctx,
		`UPDATE settings SET
		   yoomoney_account_id          = COALESCE($1, yoomoney_account_id),
		   yoomoney_client_id           = COALESCE($2, yoomoney_client_id),
		   yoomoney_client_secret       = COALESCE($3, yoomoney_client_secret),
		   yoomoney_access_token        = COALESCE($4, yoomoney_access_token),
		   yoomoney_notification_secret = COALESCE($5, yoomoney_notification_secret),
		   updated_at = now()
		 WHERE id = 1`,
		k.Wallet, k.ClientID, k.ClientSecret, k.AccessToken, k.NotificationSecret)
	return err
}

// --- packages -------------------------------------------------------------

const packageColumns = `id, title, description, generations, price_kopecks, badge, active, sort, created_at, updated_at`

func scanPackage(row pgx.Row) (domain.Package, error) {
	var p domain.Package
	err := row.Scan(&p.ID, &p.Title, &p.Description, &p.Generations, &p.PriceKopecks, &p.Badge, &p.Active, &p.Sort, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, domain.ErrNotFound
	}
	p.Normalize()
	return p, err
}

func (r *Repository) Packages(ctx context.Context, onlyActive bool) ([]domain.Package, error) {
	q := `SELECT ` + packageColumns + ` FROM packages`
	if onlyActive {
		q += ` WHERE active`
	}
	rows, err := r.db.Query(ctx, q+` ORDER BY sort, price_kopecks`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Package{}
	for rows.Next() {
		p, err := scanPackage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *Repository) Package(ctx context.Context, packageID string) (domain.Package, error) {
	return scanPackage(r.db.QueryRow(ctx, `SELECT `+packageColumns+` FROM packages WHERE id = $1`, packageID))
}

func (r *Repository) CreatePackage(ctx context.Context, p domain.Package) (domain.Package, error) {
	return scanPackage(r.db.QueryRow(ctx,
		`INSERT INTO packages (id, title, description, generations, price_kopecks, badge, active, sort)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+packageColumns,
		id.New(), p.Title, p.Description, p.Generations, p.PriceKopecks, p.Badge, p.Active, p.Sort))
}

func (r *Repository) UpdatePackage(ctx context.Context, p domain.Package) (domain.Package, error) {
	return scanPackage(r.db.QueryRow(ctx,
		`UPDATE packages SET title = $2, description = $3, generations = $4, price_kopecks = $5,
			badge = $6, active = $7, sort = $8, updated_at = now()
		 WHERE id = $1 RETURNING `+packageColumns,
		p.ID, p.Title, p.Description, p.Generations, p.PriceKopecks, p.Badge, p.Active, p.Sort))
}

// DeletePackage removes an unused package or, if purchases reference it, deactivates it.
func (r *Repository) DeletePackage(ctx context.Context, packageID string) (archived bool, err error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM packages WHERE id = $1`, packageID)
	if postgres.IsForeignKeyViolation(err) {
		tag, err = r.db.Exec(ctx, `UPDATE packages SET active = false, updated_at = now() WHERE id = $1`, packageID)
		archived = true
	}
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 0 {
		return false, domain.ErrNotFound
	}
	return archived, nil
}

// --- quota ----------------------------------------------------------------

func (r *Repository) Usage(ctx context.Context, userID string, day time.Time) (freeUsed, paidCredits int, err error) {
	err = r.db.QueryRow(ctx,
		`SELECT COALESCE((SELECT free_used FROM daily_usage WHERE user_id = $1 AND day = $2), 0),
		        COALESCE((SELECT paid_credits FROM wallets WHERE user_id = $1), 0)`,
		userID, day,
	).Scan(&freeUsed, &paidCredits)
	return freeUsed, paidCredits, err
}

// Reserve takes one free generation for today, or one paid credit, for the song.
// Calling it again for the same generation returns the original source.
func (r *Repository) Reserve(ctx context.Context, userID, generationID string, day time.Time, freeLimit int) (domain.Source, error) {
	var source domain.Source
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `SELECT source FROM reservations WHERE generation_id = $1`, generationID).Scan(&source)
		if err == nil {
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}

		if _, err := tx.Exec(ctx,
			`INSERT INTO daily_usage (user_id, day) VALUES ($1, $2) ON CONFLICT DO NOTHING`, userID, day); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx,
			`UPDATE daily_usage SET free_used = free_used + 1
			 WHERE user_id = $1 AND day = $2 AND free_used < $3`, userID, day, freeLimit)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 1 {
			source = domain.SourceFree
		} else {
			tag, err := tx.Exec(ctx,
				`UPDATE wallets SET paid_credits = paid_credits - 1, updated_at = now()
				 WHERE user_id = $1 AND paid_credits > 0`, userID)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				return domain.ErrQuotaExceeded
			}
			source = domain.SourcePaid
			if err := addLedger(ctx, tx, userID, -1, "generation", generationID); err != nil {
				return err
			}
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO reservations (generation_id, user_id, source, day) VALUES ($1, $2, $3, $4)`,
			generationID, userID, source, day)
		return err
	})
	return source, err
}

// Commit marks a reservation as spent after the song is ready.
func (r *Repository) Commit(ctx context.Context, generationID string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE reservations SET status = 'committed', updated_at = now()
		 WHERE generation_id = $1 AND status = 'held'`, generationID)
	return err
}

// Release gives the generation back when a song could not be made.
func (r *Repository) Release(ctx context.Context, generationID string) (released bool, err error) {
	err = pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var (
			userID string
			source domain.Source
			day    time.Time
			status string
		)
		err := tx.QueryRow(ctx,
			`SELECT user_id, source, day, status FROM reservations WHERE generation_id = $1 FOR UPDATE`, generationID,
		).Scan(&userID, &source, &day, &status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || status != "held" {
			return err
		}

		switch source {
		case domain.SourceFree:
			if _, err := tx.Exec(ctx,
				`UPDATE daily_usage SET free_used = GREATEST(free_used - 1, 0) WHERE user_id = $1 AND day = $2`,
				userID, day); err != nil {
				return err
			}
		case domain.SourcePaid:
			if err := addCredits(ctx, tx, userID, 1, "refund", generationID); err != nil {
				return err
			}
		}
		released = true
		_, err = tx.Exec(ctx,
			`UPDATE reservations SET status = 'released', updated_at = now() WHERE generation_id = $1`, generationID)
		return err
	})
	return released, err
}

// Grant adds paid credits by hand (support, promo).
func (r *Repository) Grant(ctx context.Context, userID string, credits int, reason string) (int, error) {
	var balance int
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := addCredits(ctx, tx, userID, credits, "grant", reason); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `SELECT paid_credits FROM wallets WHERE user_id = $1`, userID).Scan(&balance)
	})
	return balance, err
}

func addCredits(ctx context.Context, tx pgx.Tx, userID string, delta int, reason, ref string) error {
	if _, err := tx.Exec(ctx,
		`INSERT INTO wallets (user_id, paid_credits) VALUES ($1, $2)
		 ON CONFLICT (user_id) DO UPDATE SET paid_credits = wallets.paid_credits + EXCLUDED.paid_credits, updated_at = now()`,
		userID, delta); err != nil {
		return err
	}
	return addLedger(ctx, tx, userID, delta, reason, ref)
}

func addLedger(ctx context.Context, tx pgx.Tx, userID string, delta int, reason, ref string) error {
	_, err := tx.Exec(ctx,
		`INSERT INTO ledger (user_id, delta, reason, ref) VALUES ($1, $2, $3, $4)`, userID, delta, reason, ref)
	return err
}

// --- purchases ------------------------------------------------------------

const purchaseColumns = `id, user_id, package_id, title, generations, amount_kopecks, status, provider,
	provider_payment_id, confirmation_url, is_test, created_at, paid_at,
	provider_operation_id, paid_kopecks, received_kopecks, confirmed_by`

func scanPurchase(row pgx.Row) (domain.Purchase, error) {
	var p domain.Purchase
	err := row.Scan(&p.ID, &p.UserID, &p.PackageID, &p.Title, &p.Generations, &p.AmountKopecks, &p.Status,
		&p.Provider, &p.ProviderPaymentID, &p.ConfirmationURL, &p.IsTest, &p.CreatedAt, &p.PaidAt,
		&p.OperationID, &p.PaidKopecks, &p.ReceivedKopecks, &p.ConfirmedBy)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, domain.ErrNotFound
	}
	p.AmountLabel = domain.FormatRub(p.AmountKopecks)
	return p, err
}

func (r *Repository) CreatePurchase(ctx context.Context, p domain.Purchase) (domain.Purchase, error) {
	return scanPurchase(r.db.QueryRow(ctx,
		`INSERT INTO purchases (id, user_id, package_id, title, generations, amount_kopecks, provider, is_test)
		 VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+purchaseColumns,
		p.ID, p.UserID, p.PackageID, p.Title, p.Generations, p.AmountKopecks, p.Provider, p.IsTest))
}

func (r *Repository) AttachPayment(ctx context.Context, purchaseID, paymentID, confirmationURL string) error {
	_, err := r.db.Exec(ctx,
		`UPDATE purchases SET provider_payment_id = $2, confirmation_url = $3 WHERE id = $1`,
		purchaseID, paymentID, confirmationURL)
	return err
}

func (r *Repository) Purchase(ctx context.Context, purchaseID string) (domain.Purchase, error) {
	return scanPurchase(r.db.QueryRow(ctx, `SELECT `+purchaseColumns+` FROM purchases WHERE id = $1`, purchaseID))
}

func (r *Repository) PurchaseByPayment(ctx context.Context, provider, paymentID string) (domain.Purchase, error) {
	return scanPurchase(r.db.QueryRow(ctx,
		`SELECT `+purchaseColumns+` FROM purchases WHERE provider = $1 AND provider_payment_id = $2`, provider, paymentID))
}

// CompletePurchase credits the wallet exactly once, however many notifications arrive.
// A purchase that expired unpaid is still completed when the money shows up later.
func (r *Repository) CompletePurchase(ctx context.Context, purchaseID string, c domain.Confirmation) (domain.Purchase, bool, error) {
	var (
		purchase domain.Purchase
		credited bool
	)
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		p, err := scanPurchase(tx.QueryRow(ctx,
			`UPDATE purchases SET status = 'succeeded', paid_at = now(), confirmed_by = $2,
			        provider_operation_id = $3, paid_kopecks = $4, received_kopecks = $5
			 WHERE id = $1 AND status IN ('pending', 'canceled') RETURNING `+purchaseColumns,
			purchaseID, c.By, c.OperationID, nullInt(c.PaidKopecks), nullInt(c.ReceivedKopecks)))
		if errors.Is(err, domain.ErrNotFound) {
			purchase, err = scanPurchase(tx.QueryRow(ctx, `SELECT `+purchaseColumns+` FROM purchases WHERE id = $1`, purchaseID))
			return err
		}
		if postgres.IsUniqueViolation(err) {
			return domain.ErrOperationUsed
		}
		if err != nil {
			return err
		}
		purchase, credited = p, true
		return addCredits(ctx, tx, p.UserID, p.Generations, "purchase", p.ID)
	})
	return purchase, credited, err
}

func nullInt(v int) *int {
	if v <= 0 {
		return nil
	}
	return &v
}

// PendingPurchases lists unpaid purchases of a provider created after since, oldest first.
func (r *Repository) PendingPurchases(ctx context.Context, provider string, since time.Time) ([]domain.Purchase, error) {
	return r.queryPurchases(ctx,
		`SELECT `+purchaseColumns+` FROM purchases
		 WHERE provider = $1 AND status = 'pending' AND created_at >= $2
		 ORDER BY created_at LIMIT 500`, provider, since)
}

// ExpirePurchases cancels purchases left unpaid since before the given moment.
func (r *Repository) ExpirePurchases(ctx context.Context, provider string, before time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE purchases SET status = 'canceled' WHERE provider = $1 AND status = 'pending' AND created_at < $2`,
		provider, before)
	return tag.RowsAffected(), err
}

func (r *Repository) CancelPurchase(ctx context.Context, purchaseID string) error {
	_, err := r.db.Exec(ctx, `UPDATE purchases SET status = 'canceled' WHERE id = $1 AND status = 'pending'`, purchaseID)
	return err
}

func (r *Repository) RecentPurchases(ctx context.Context, limit int) ([]domain.Purchase, error) {
	items, err := r.queryPurchases(ctx, `SELECT `+purchaseColumns+` FROM purchases ORDER BY created_at DESC LIMIT $1`, limit)
	for i := range items {
		items[i].ConfirmationURL = ""
	}
	return items, err
}

func (r *Repository) queryPurchases(ctx context.Context, sql string, args ...any) ([]domain.Purchase, error) {
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Purchase{}
	for rows.Next() {
		p, err := scanPurchase(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- payment journal ------------------------------------------------------

func (r *Repository) AddPaymentEvent(ctx context.Context, e domain.PaymentEvent) error {
	var purchaseID *string
	if e.PurchaseID != "" {
		purchaseID = &e.PurchaseID
	}
	_, err := r.db.Exec(ctx,
		`INSERT INTO payment_events (provider, kind, result, purchase_id, operation_id, amount_kopecks, message)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		e.Provider, e.Kind, e.Result, purchaseID, e.OperationID, e.AmountKopecks, e.Message)
	return err
}

func (r *Repository) PaymentEvents(ctx context.Context, limit int) ([]domain.PaymentEvent, error) {
	rows, err := r.db.Query(ctx,
		`SELECT id, provider, kind, result, COALESCE(purchase_id::text, ''), operation_id, amount_kopecks, message, created_at
		 FROM payment_events ORDER BY created_at DESC, id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.PaymentEvent{}
	for rows.Next() {
		var e domain.PaymentEvent
		if err := rows.Scan(&e.ID, &e.Provider, &e.Kind, &e.Result, &e.PurchaseID, &e.OperationID, &e.AmountKopecks, &e.Message, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// LastPaymentEvent returns when an event of the kind last happened (nil if never).
func (r *Repository) LastPaymentEvent(ctx context.Context, kind string) (*time.Time, error) {
	var at *time.Time
	err := r.db.QueryRow(ctx, `SELECT max(created_at) FROM payment_events WHERE kind = $1`, kind).Scan(&at)
	return at, err
}

// TrimPaymentEvents keeps the journal to the most recent rows.
func (r *Repository) TrimPaymentEvents(ctx context.Context, keep int) error {
	_, err := r.db.Exec(ctx,
		`DELETE FROM payment_events WHERE id < (SELECT id FROM payment_events ORDER BY id DESC OFFSET $1 LIMIT 1)`, keep)
	return err
}
