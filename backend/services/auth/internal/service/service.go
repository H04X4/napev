// Package service implements sign-in, session refresh and admin login.
package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"napev/pkg/auth"
	"napev/pkg/events"
	"napev/services/auth/internal/domain"
	"napev/services/auth/internal/provider"
	"napev/services/auth/internal/repository"
)

type Options struct {
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	AdminTTL   time.Duration
}

// UserEraser deletes what other services keep about a person.
type UserEraser interface {
	EraseUser(ctx context.Context, userID string) error
}

type Service struct {
	repo      *repository.Repository
	eraser    UserEraser
	tokens    *auth.Tokens
	verifiers map[domain.Provider]provider.Verifier
	events    events.Publisher
	log       *slog.Logger
	opts      Options
	limiter   *attemptLimiter
}

func New(repo *repository.Repository, eraser UserEraser, tokens *auth.Tokens, verifiers map[domain.Provider]provider.Verifier,
	pub events.Publisher, log *slog.Logger, opts Options) *Service {
	return &Service{
		repo:      repo,
		eraser:    eraser,
		tokens:    tokens,
		verifiers: verifiers,
		events:    pub,
		log:       log,
		opts:      opts,
		limiter:   newAttemptLimiter(5, 15*time.Minute),
	}
}

// Session is returned to the mobile app after sign-in or refresh.
type Session struct {
	AccessToken  string      `json:"access_token"`
	RefreshToken string      `json:"refresh_token"`
	TokenType    string      `json:"token_type"`
	ExpiresIn    int64       `json:"expires_in"`
	User         domain.User `json:"user"`
	IsNewUser    bool        `json:"is_new_user"`
}

// SignIn verifies the provider token and opens a session.
func (s *Service) SignIn(ctx context.Context, p domain.Provider, accessToken, deviceID string) (Session, error) {
	verifier, ok := s.verifiers[p]
	if !ok {
		return Session{}, domain.ErrProviderDisabled
	}
	ext, err := verifier.Verify(ctx, accessToken)
	if err != nil {
		return Session{}, err
	}
	return s.openSession(ctx, ext, deviceID)
}

func (s *Service) openSession(ctx context.Context, ext domain.ExternalIdentity, deviceID string) (Session, error) {
	user, created, err := s.repo.UpsertByIdentity(ctx, ext)
	if err != nil {
		return Session{}, err
	}
	session, err := s.issue(ctx, user)
	if err != nil {
		return Session{}, err
	}
	session.IsNewUser = created

	eventType := events.UserSignedIn
	if created {
		eventType = events.UserSignedUp
	}
	s.events.Publish(events.Event{
		Type:     eventType,
		UserID:   user.ID,
		DeviceID: deviceID,
		Props:    map[string]any{"provider": string(ext.Provider)},
	})
	return session, nil
}

func (s *Service) issue(ctx context.Context, user domain.User) (Session, error) {
	access, _, err := s.tokens.Issue(user.ID, auth.RoleUser, auth.AudienceApp, s.opts.AccessTTL)
	if err != nil {
		return Session{}, err
	}
	refresh, hash := newRefreshToken()
	if err := s.repo.CreateRefreshToken(ctx, hash, user.ID, time.Now().Add(s.opts.RefreshTTL)); err != nil {
		return Session{}, err
	}
	return Session{
		AccessToken:  access,
		RefreshToken: refresh,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.opts.AccessTTL.Seconds()),
		User:         user,
	}, nil
}

// Refresh rotates the refresh token and issues a new access token.
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Session, error) {
	newToken, newHash := newRefreshToken()
	userID, err := s.repo.RotateRefreshToken(ctx, hashToken(refreshToken), newHash, s.opts.RefreshTTL)
	if err != nil {
		if errors.Is(err, domain.ErrRefreshReused) {
			s.log.Warn("refresh token reuse detected, sessions revoked", "user_id", userID)
		}
		return Session{}, err
	}
	user, err := s.repo.UserByID(ctx, userID)
	if err != nil {
		return Session{}, err
	}
	access, _, err := s.tokens.Issue(user.ID, auth.RoleUser, auth.AudienceApp, s.opts.AccessTTL)
	if err != nil {
		return Session{}, err
	}
	return Session{
		AccessToken:  access,
		RefreshToken: newToken,
		TokenType:    "Bearer",
		ExpiresIn:    int64(s.opts.AccessTTL.Seconds()),
		User:         user,
	}, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	return s.repo.RevokeRefreshToken(ctx, hashToken(refreshToken))
}

func (s *Service) Me(ctx context.Context, userID string) (domain.User, error) {
	return s.repo.UserByID(ctx, userID)
}

// DeleteAccount erases the person's songs first, then their profile and sign-in links,
// so a failure leaves the account in place for a retry instead of half-deleted.
func (s *Service) DeleteAccount(ctx context.Context, userID string) error {
	if err := s.eraser.EraseUser(ctx, userID); err != nil {
		return fmt.Errorf("erase songs: %w", err)
	}
	if err := s.repo.DeleteUser(ctx, userID); err != nil {
		return err
	}
	s.events.Publish(events.Event{Type: events.UserDeleted, UserID: userID})
	return nil
}

// AdminSession is returned to the web admin panel.
type AdminSession struct {
	AccessToken string       `json:"access_token"`
	ExpiresAt   time.Time    `json:"expires_at"`
	Admin       domain.Admin `json:"admin"`
}

// AdminLogin checks email and password with a per-email attempt limit.
func (s *Service) AdminLogin(ctx context.Context, email, password string) (AdminSession, error) {
	key := strings.ToLower(strings.TrimSpace(email))
	if !s.limiter.allow(key) {
		return AdminSession{}, domain.ErrTooManyAttempts
	}
	admin, err := s.repo.AdminByEmail(ctx, key)
	if errors.Is(err, domain.ErrNotFound) {
		// Spend the same time as a real comparison so emails can't be probed by timing.
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password))
		return AdminSession{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return AdminSession{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(password)) != nil {
		return AdminSession{}, domain.ErrInvalidCredentials
	}
	s.limiter.reset(key)

	token, exp, err := s.tokens.Issue(admin.ID, auth.RoleAdmin, auth.AudienceAdmin, s.opts.AdminTTL)
	if err != nil {
		return AdminSession{}, err
	}
	s.repo.TouchAdminLogin(ctx, admin.ID)
	return AdminSession{AccessToken: token, ExpiresAt: exp, Admin: admin}, nil
}

func (s *Service) AdminMe(ctx context.Context, adminID string) (domain.Admin, error) {
	return s.repo.AdminByID(ctx, adminID)
}

// EnsureAdmin creates the bootstrap administrator from env on first start.
func (s *Service) EnsureAdmin(ctx context.Context, email, password string) error {
	if email == "" || password == "" {
		return nil
	}
	if len(password) < 10 {
		return errors.New("ADMIN_PASSWORD must be at least 10 characters")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return err
	}
	created, err := s.repo.CreateAdminIfMissing(ctx, strings.ToLower(email), "Администратор", string(hash))
	if err != nil {
		return err
	}
	if created {
		s.log.Info("bootstrap admin created", "email", email)
	}
	return nil
}

var dummyHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("timing-equalizer"), 12)
	return h
})

func newRefreshToken() (token, hash string) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	token = base64.RawURLEncoding.EncodeToString(b[:])
	return token, hashToken(token)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// attemptLimiter is a small in-memory brute-force guard for admin login.
type attemptLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newAttemptLimiter(max int, window time.Duration) *attemptLimiter {
	return &attemptLimiter{max: max, window: window, hits: map[string][]time.Time{}}
}

func (l *attemptLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.max {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}

func (l *attemptLimiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}
