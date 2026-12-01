// Package service implements quotas, purchases and the admin pricing controls.
package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"

	"napev/pkg/events"
	"napev/pkg/notify"
	"napev/services/billing/internal/domain"
	"napev/services/billing/internal/payment"
	"napev/services/billing/internal/repository"
)

type Service struct {
	repo          *repository.Repository
	gateway       payment.Gateway
	events        events.Publisher
	notifier      notify.Sender
	log           *slog.Logger
	publicBaseURL string
	appReturnURL  string
	yooMoney      YooMoneyConfig
	ym            *payment.YooMoney // set when YooMoney is the provider
	sealer        *sealer
	oauthStates   *stateStore
	checks        *throttle
	autoCheck     autoCheckState
	syncMu        sync.Mutex
	journaled     sync.Map // see journalOnce
	now           func() time.Time
}

// YooMoneyConfig holds the owner's YooMoney settings from env.
type YooMoneyConfig struct {
	ClientID           string
	ClientSecret       string
	Wallet             string // pinned wallet: OAuth may only connect this one
	AccessToken        string // overrides the token stored in the database
	NotificationSecret string // overrides the secret entered in the panel
	// SecretKey encrypts the token and secret stored in the database.
	SecretKey string
}

func New(repo *repository.Repository, gateway payment.Gateway, pub events.Publisher, notifier notify.Sender, log *slog.Logger,
	publicBaseURL, appReturnURL string, yooMoney YooMoneyConfig) *Service {
	s := &Service{
		repo:          repo,
		gateway:       gateway,
		events:        pub,
		notifier:      notifier,
		log:           log,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
		appReturnURL:  appReturnURL,
		yooMoney:      yooMoney,
		sealer:        newSealer(yooMoney.SecretKey),
		oauthStates:   newStateStore(10 * time.Minute),
		checks:        &throttle{last: map[string]time.Time{}},
		now:           time.Now,
	}
	s.ym, _ = gateway.(*payment.YooMoney)
	return s
}

// today returns the local calendar day (as a UTC midnight date) and the next reset moment.
func (s *Service) today(settings domain.Settings) (day time.Time, resetsAt time.Time) {
	local := s.now().In(settings.Location())
	day = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	resetsAt = time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, settings.Location())
	return day, resetsAt
}

func (s *Service) Balance(ctx context.Context, userID string) (domain.Balance, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return domain.Balance{}, err
	}
	day, resetsAt := s.today(settings)
	freeUsed, paid, err := s.repo.Usage(ctx, userID, day)
	if err != nil {
		return domain.Balance{}, err
	}
	packages, err := s.repo.Packages(ctx, true)
	if err != nil {
		return domain.Balance{}, err
	}
	freeLeft := max(settings.FreeDailyLimit-freeUsed, 0)
	return domain.Balance{
		FreeDailyLimit: settings.FreeDailyLimit,
		FreeUsedToday:  min(freeUsed, settings.FreeDailyLimit),
		FreeLeftToday:  freeLeft,
		PaidCredits:    paid,
		TotalAvailable: freeLeft + paid,
		ResetsAt:       resetsAt,
		Packages:       packages,
	}, nil
}

func (s *Service) Packages(ctx context.Context) ([]domain.Package, error) {
	return s.repo.Packages(ctx, true)
}

// Reserve is called by the generation service before a song is queued.
func (s *Service) Reserve(ctx context.Context, userID, generationID string) (domain.Source, error) {
	settings, err := s.repo.Settings(ctx)
	if err != nil {
		return "", err
	}
	day, _ := s.today(settings)
	source, err := s.repo.Reserve(ctx, userID, generationID, day, settings.FreeDailyLimit)
	if errors.Is(err, domain.ErrQuotaExceeded) {
		s.events.Publish(events.Event{Type: events.QuotaExceeded, UserID: userID})
	}
	return source, err
}

func (s *Service) Commit(ctx context.Context, generationID string) error {
	return s.repo.Commit(ctx, generationID)
}

func (s *Service) Release(ctx context.Context, generationID string) error {
	released, err := s.repo.Release(ctx, generationID)
	if released {
		s.log.Info("quota released", "generation_id", generationID)
	}
	return err
}
