// Package repository persists users, identities, refresh tokens and admins.
package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"napev/pkg/id"
	"napev/services/auth/internal/domain"
)

type Repository struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Repository { return &Repository{db: db} }

const userColumns = `u.id, u.display_name, u.first_name, u.last_name, u.email, u.avatar_url, u.created_at,
	COALESCE((SELECT array_agg(i.provider ORDER BY i.created_at) FROM identities i WHERE i.user_id = u.id), '{}')`

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(&u.ID, &u.DisplayName, &u.FirstName, &u.LastName, &u.Email, &u.AvatarURL, &u.CreatedAt, &u.Providers)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, domain.ErrNotFound
	}
	return u, err
}

// UpsertByIdentity finds the user linked to the identity or creates one.
// Profile fields are refreshed from the provider on every sign-in.
func (r *Repository) UpsertByIdentity(ctx context.Context, ext domain.ExternalIdentity) (domain.User, bool, error) {
	var (
		user    domain.User
		created bool
	)
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var userID string
		err := tx.QueryRow(ctx,
			`SELECT user_id FROM identities WHERE provider = $1 AND external_id = $2 FOR UPDATE`,
			ext.Provider, ext.ExternalID,
		).Scan(&userID)

		switch {
		case errors.Is(err, pgx.ErrNoRows):
			userID = id.New()
			created = true
			if _, err := tx.Exec(ctx,
				`INSERT INTO users (id, display_name, first_name, last_name, email, avatar_url)
				 VALUES ($1, $2, $3, $4, $5, $6)`,
				userID, ext.DisplayName(), ext.FirstName, ext.LastName, ext.Email, ext.AvatarURL,
			); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx,
				`INSERT INTO identities (provider, external_id, user_id) VALUES ($1, $2, $3)`,
				ext.Provider, ext.ExternalID, userID,
			); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if _, err := tx.Exec(ctx,
				`UPDATE users SET
					display_name  = COALESCE(NULLIF($2, ''), display_name),
					first_name    = COALESCE(NULLIF($3, ''), first_name),
					last_name     = COALESCE(NULLIF($4, ''), last_name),
					email         = COALESCE(NULLIF($5, ''), email),
					avatar_url    = COALESCE(NULLIF($6, ''), avatar_url),
					last_login_at = now()
				 WHERE id = $1`,
				userID, ext.DisplayName(), ext.FirstName, ext.LastName, ext.Email, ext.AvatarURL,
			); err != nil {
				return err
			}
		}

		user, err = scanUser(tx.QueryRow(ctx, `SELECT `+userColumns+` FROM users u WHERE u.id = $1`, userID))
		return err
	})
	return user, created, err
}

func (r *Repository) UserByID(ctx context.Context, userID string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx,
		`SELECT `+userColumns+` FROM users u WHERE u.id = $1 AND u.deleted_at IS NULL`, userID))
}

// DeleteUser anonymises the profile, unlinks identities and revokes sessions.
func (r *Repository) DeleteUser(ctx context.Context, userID string) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`UPDATE users SET display_name = '', first_name = '', last_name = '', email = '', avatar_url = '',
				deleted_at = now()
			 WHERE id = $1 AND deleted_at IS NULL`, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return domain.ErrNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM identities WHERE user_id = $1`, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
		return err
	})
}

func (r *Repository) CreateRefreshToken(ctx context.Context, hash, userID string, expiresAt time.Time) error {
	_, err := r.db.Exec(ctx,
		`INSERT INTO refresh_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
		hash, userID, expiresAt)
	return err
}

// RotateRefreshToken atomically revokes oldHash and stores newHash.
// Presenting an already-rotated token revokes the whole session family.
func (r *Repository) RotateRefreshToken(ctx context.Context, oldHash, newHash string, ttl time.Duration) (string, error) {
	var userID string
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var (
			expiresAt time.Time
			revokedAt *time.Time
			deletedAt *time.Time
		)
		err := tx.QueryRow(ctx,
			`SELECT t.user_id, t.expires_at, t.revoked_at, u.deleted_at
			 FROM refresh_tokens t JOIN users u ON u.id = t.user_id
			 WHERE t.token_hash = $1 FOR UPDATE OF t`, oldHash,
		).Scan(&userID, &expiresAt, &revokedAt, &deletedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrRefreshInvalid
		}
		if err != nil {
			return err
		}
		if deletedAt != nil || time.Now().After(expiresAt) {
			return domain.ErrRefreshInvalid
		}
		if revokedAt != nil {
			return domain.ErrRefreshReused
		}
		if _, err := tx.Exec(ctx,
			`UPDATE refresh_tokens SET revoked_at = now(), replaced_by = $2 WHERE token_hash = $1`,
			oldHash, newHash); err != nil {
			return err
		}
		_, err = tx.Exec(ctx,
			`INSERT INTO refresh_tokens (token_hash, user_id, expires_at) VALUES ($1, $2, $3)`,
			newHash, userID, time.Now().Add(ttl))
		return err
	})
	if errors.Is(err, domain.ErrRefreshReused) {
		// A rotated token came back: someone else may hold it. The transaction
		// rolled back, so revoke every live session outside of it.
		_, _ = r.db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
	}
	return userID, err
}

func (r *Repository) RevokeRefreshToken(ctx context.Context, hash string) error {
	_, err := r.db.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE token_hash = $1 AND revoked_at IS NULL`, hash)
	return err
}

func (r *Repository) AdminByEmail(ctx context.Context, email string) (domain.Admin, error) {
	var a domain.Admin
	err := r.db.QueryRow(ctx,
		`SELECT id, email, name, password_hash FROM admins WHERE lower(email) = lower($1)`, email,
	).Scan(&a.ID, &a.Email, &a.Name, &a.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, domain.ErrNotFound
	}
	return a, err
}

func (r *Repository) AdminByID(ctx context.Context, adminID string) (domain.Admin, error) {
	var a domain.Admin
	err := r.db.QueryRow(ctx, `SELECT id, email, name, password_hash FROM admins WHERE id = $1`, adminID).
		Scan(&a.ID, &a.Email, &a.Name, &a.PasswordHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, domain.ErrNotFound
	}
	return a, err
}

func (r *Repository) CreateAdminIfMissing(ctx context.Context, email, name, passwordHash string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`INSERT INTO admins (id, email, name, password_hash) VALUES ($1, $2, $3, $4)
		 ON CONFLICT (email) DO NOTHING`,
		id.New(), email, name, passwordHash)
	return tag.RowsAffected() == 1, err
}

func (r *Repository) TouchAdminLogin(ctx context.Context, adminID string) {
	_, _ = r.db.Exec(ctx, `UPDATE admins SET last_login_at = now() WHERE id = $1`, adminID)
}
