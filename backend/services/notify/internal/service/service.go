// Package service implements inboxes, automatic notifications and admin broadcasts.
package service

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"napev/pkg/id"
	"napev/pkg/notify"
	"napev/services/notify/internal/domain"
	"napev/services/notify/internal/repository"
)

type Service struct {
	repo *repository.Repository
	log  *slog.Logger
	now  func() time.Time
}

func New(repo *repository.Repository, log *slog.Logger) *Service {
	return &Service{repo: repo, log: log, now: time.Now}
}

// Inbox is what the app polls: the latest notifications and the unread count.
type Inbox struct {
	Items  []domain.Notification `json:"items"`
	Unread int                   `json:"unread"`
}

func (s *Service) Inbox(ctx context.Context, userID string, limit int) (Inbox, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if err := s.repo.Touch(ctx, userID); err != nil {
		return Inbox{}, err
	}
	items, unread, err := s.repo.Inbox(ctx, userID, limit)
	if items == nil {
		items = []domain.Notification{}
	}
	return Inbox{Items: items, Unread: unread}, err
}

func (s *Service) MarkRead(ctx context.Context, userID string, ids []string) error {
	valid := ids[:0]
	for _, v := range ids {
		if id.Valid(v) {
			valid = append(valid, v)
		}
	}
	if len(ids) > 0 && len(valid) == 0 {
		return nil
	}
	return s.repo.MarkRead(ctx, userID, valid)
}

func (s *Service) SetPush(ctx context.Context, userID string, enabled bool, appVersion string) error {
	appVersion = strings.TrimSpace(appVersion)
	if len(appVersion) > 32 {
		appVersion = appVersion[:32]
	}
	return s.repo.SetPush(ctx, userID, enabled, appVersion)
}

// Notify stores an automatic notification from another service.
func (s *Service) Notify(ctx context.Context, n notify.Notification) error {
	if !id.Valid(n.UserID) {
		return &domain.ValidationError{Message: "user_id is required"}
	}
	title, body, action, err := domain.Render(n)
	if err != nil {
		return err
	}
	return s.repo.Add(ctx, domain.Notification{
		UserID: n.UserID, Kind: n.Kind, Title: title, Body: body, Action: action, Ref: n.Ref,
	})
}

func (s *Service) EraseUser(ctx context.Context, userID string) error {
	return s.repo.EraseUser(ctx, userID)
}

// Overview is the admin "Рассылки" page.
type Overview struct {
	Audience   domain.Audience    `json:"audience"`
	Broadcasts []domain.Broadcast `json:"broadcasts"`
	Automatic  []domain.KindStats `json:"automatic"`
}

func (s *Service) Overview(ctx context.Context) (Overview, error) {
	audience, err := s.repo.Audience(ctx)
	if err != nil {
		return Overview{}, err
	}
	broadcasts, err := s.repo.Broadcasts(ctx, 50)
	if err != nil {
		return Overview{}, err
	}
	automatic, err := s.repo.KindStats(ctx, s.now().Add(-7*24*time.Hour))
	if err != nil {
		return Overview{}, err
	}
	if broadcasts == nil {
		broadcasts = []domain.Broadcast{}
	}
	if automatic == nil {
		automatic = []domain.KindStats{}
	}
	return Overview{Audience: audience, Broadcasts: broadcasts, Automatic: automatic}, nil
}

// SendBroadcast publishes a message to everyone; phones pick it up on their next check.
func (s *Service) SendBroadcast(ctx context.Context, adminID string, b domain.Broadcast) (domain.Broadcast, error) {
	b.Normalize()
	if err := b.Validate(); err != nil {
		return domain.Broadcast{}, err
	}
	b.ID = id.New()
	b.CreatedBy = adminID
	created, err := s.repo.CreateBroadcast(ctx, b)
	if err == nil {
		s.log.Info("broadcast sent", "broadcast_id", created.ID, "audience", created.Audience)
	}
	return created, err
}

func (s *Service) DeleteBroadcast(ctx context.Context, broadcastID string) error {
	return s.repo.DeleteBroadcast(ctx, broadcastID)
}
