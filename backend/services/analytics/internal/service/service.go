// Package service ingests events and builds the admin dashboard report.
package service

import (
	"context"
	"encoding/json"
	"math"
	"regexp"
	"time"

	"golang.org/x/sync/errgroup"

	"napev/pkg/id"
	"napev/services/analytics/internal/domain"
	"napev/services/analytics/internal/repository"
)

type Service struct {
	repo *repository.Repository
	tz   *time.Location
	now  func() time.Time
}

func New(repo *repository.Repository, timezone string) (*Service, error) {
	loc, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, err
	}
	return &Service{repo: repo, tz: loc, now: time.Now}, nil
}

var typeRe = regexp.MustCompile(`^[a-z_]{2,32}\.[a-z_]{2,32}$`)

const maxBatch = 500

// Ingest stores a batch. Events from the app are limited to a known set of types
// and always attributed to the authenticated user (never to a user id in the body).
func (s *Service) Ingest(ctx context.Context, batch []domain.Event, fromClient bool, callerUserID string) (int, error) {
	if len(batch) > maxBatch {
		batch = batch[:maxBatch]
	}
	now := s.now().UTC()
	clean := make([]domain.Event, 0, len(batch))
	for _, e := range batch {
		if !typeRe.MatchString(e.Type) {
			continue
		}
		if fromClient {
			if !domain.ClientEventTypes[e.Type] {
				continue
			}
			e.UserID = callerUserID
		}
		if e.UserID != "" && !id.Valid(e.UserID) {
			e.UserID = ""
		}
		if len(e.DeviceID) > 64 {
			e.DeviceID = e.DeviceID[:64]
		}
		if raw, _ := json.Marshal(e.Props); len(raw) > 4096 {
			e.Props = nil
		}
		if e.OccurredAt.IsZero() || e.OccurredAt.After(now.Add(5*time.Minute)) || e.OccurredAt.Before(now.Add(-7*24*time.Hour)) {
			e.OccurredAt = now
		}
		clean = append(clean, e)
	}
	if len(clean) == 0 {
		return 0, nil
	}
	return len(clean), s.repo.Insert(ctx, clean)
}

// Overview builds the dashboard for the last `days` calendar days including today.
func (s *Service) Overview(ctx context.Context, days int) (domain.Overview, error) {
	if days < 1 || days > 365 {
		days = 30
	}
	local := s.now().In(s.tz)
	to := time.Date(local.Year(), local.Month(), local.Day()+1, 0, 0, 0, 0, s.tz)
	from := to.AddDate(0, 0, -days)
	prevFrom := from.AddDate(0, 0, -days)

	var (
		cur, prev                              repository.Totals
		series                                 []domain.DayPoint
		occasions, genres, moods, voices, prov []domain.Bucket
		hours                                  []domain.Bucket
		funnel                                 repository.FunnelCounts
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) { cur, err = s.repo.Totals(gctx, from, to); return })
	g.Go(func() (err error) { prev, err = s.repo.Totals(gctx, prevFrom, from); return })
	g.Go(func() (err error) { series, err = s.repo.Series(gctx, from, to, s.tz.String()); return })
	g.Go(func() (err error) {
		occasions, err = s.repo.Breakdown(gctx, from, to, "song.requested", "occasion")
		return
	})
	g.Go(func() (err error) { genres, err = s.repo.Breakdown(gctx, from, to, "song.requested", "genre"); return })
	g.Go(func() (err error) { moods, err = s.repo.Breakdown(gctx, from, to, "song.requested", "mood"); return })
	g.Go(func() (err error) { voices, err = s.repo.Breakdown(gctx, from, to, "song.requested", "voice"); return })
	g.Go(func() (err error) { prov, err = s.repo.Breakdown(gctx, from, to, "user.signed_up", "provider"); return })
	g.Go(func() (err error) { hours, err = s.repo.HourOfDay(gctx, from, to, s.tz.String()); return })
	g.Go(func() (err error) { funnel, err = s.repo.Funnel(gctx, from, to); return })
	if err := g.Wait(); err != nil {
		return domain.Overview{}, err
	}

	return domain.Overview{
		Period:       domain.Period{From: from, To: to, Days: days},
		Timezone:     s.tz.String(),
		KPIs:         kpis(cur, prev),
		Series:       series,
		Occasions:    occasions,
		Genres:       genres,
		Moods:        moods,
		Voices:       voices,
		Providers:    prov,
		HourOfDay:    hours,
		QuotaBlocked: cur.QuotaBlocked,
		Funnel: []domain.FunnelStep{
			{Key: "opened", Label: "Открыли приложение", Count: funnel.Opened},
			{Key: "onboarded", Label: "Прошли онбординг", Count: funnel.Onboarded},
			{Key: "signed_up", Label: "Зарегистрировались", Count: funnel.SignedUp},
			{Key: "created", Label: "Создали песню", Count: funnel.Created},
			{Key: "paid", Label: "Оплатили пакет", Count: funnel.Paid},
		},
		GeneratedAt: s.now().UTC(),
	}, nil
}

func kpis(cur, prev repository.Totals) domain.KPIs {
	k := func(c, p float64) domain.KPI { return domain.KPI{Value: round(c), Previous: round(p)} }
	return domain.KPIs{
		NewUsers:       k(float64(cur.NewUsers), float64(prev.NewUsers)),
		ActiveUsers:    k(float64(cur.ActiveUsers), float64(prev.ActiveUsers)),
		SongsRequested: k(float64(cur.SongsRequested), float64(prev.SongsRequested)),
		SongsReady:     k(float64(cur.SongsReady), float64(prev.SongsReady)),
		SuccessRate:    k(ratio(cur.SongsReady, cur.SongsReady+cur.SongsFailed), ratio(prev.SongsReady, prev.SongsReady+prev.SongsFailed)),
		RevenueRub:     k(float64(cur.RevenueKopecks)/100, float64(prev.RevenueKopecks)/100),
		Purchases:      k(float64(cur.Purchases), float64(prev.Purchases)),
		PayingUsers:    k(float64(cur.PayingUsers), float64(prev.PayingUsers)),
		Conversion:     k(ratio(cur.PayingUsers, cur.ActiveUsers), ratio(prev.PayingUsers, prev.ActiveUsers)),
		ARPPU:          k(div(float64(cur.RevenueKopecks)/100, cur.PayingUsers), div(float64(prev.RevenueKopecks)/100, prev.PayingUsers)),
		PaidShare:      k(ratio(cur.PaidSongs, cur.SongsRequested), ratio(prev.PaidSongs, prev.SongsRequested)),
		AvgReadySec:    k(cur.AvgReadySec, prev.AvgReadySec),
	}
}

func ratio(a, b int) float64 {
	if b == 0 {
		return 0
	}
	return float64(a) / float64(b)
}

func div(a float64, b int) float64 {
	if b == 0 {
		return 0
	}
	return a / float64(b)
}

func round(v float64) float64 { return math.Round(v*10000) / 10000 }
