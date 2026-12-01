// Package events publishes product analytics events to the analytics service.
// Publishing never blocks a request: events are buffered and sent in batches,
// and dropped (with a warning) if the analytics service is down for long.
package events

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"napev/pkg/httpx"
)

// Event types emitted by backend services.
const (
	UserSignedUp   = "user.signed_up"
	UserSignedIn   = "user.signed_in"
	UserDeleted    = "user.deleted"
	SongRequested  = "song.requested"
	SongCompleted  = "song.completed"
	SongFailed     = "song.failed"
	PurchaseCreate = "purchase.created"
	PurchasePaid   = "purchase.paid"
	QuotaExceeded  = "quota.exceeded"
	CreditsGranted = "credits.granted"
)

type Event struct {
	Type       string         `json:"type"`
	UserID     string         `json:"user_id,omitempty"`
	DeviceID   string         `json:"device_id,omitempty"`
	Props      map[string]any `json:"props,omitempty"`
	OccurredAt time.Time      `json:"occurred_at"`
}

type Publisher interface {
	Publish(e Event)
	Close()
}

// Batch is the payload accepted by POST /internal/events.
type Batch struct {
	Events []Event `json:"events"`
}

type HTTPPublisher struct {
	client *httpx.Client
	log    *slog.Logger
	ch     chan Event
	wg     sync.WaitGroup
}

// NewHTTPPublisher starts a background sender. Call Close on shutdown to flush.
func NewHTTPPublisher(analyticsURL, internalToken string, log *slog.Logger) *HTTPPublisher {
	p := &HTTPPublisher{
		client: httpx.NewClient(analyticsURL, internalToken, 5*time.Second),
		log:    log,
		ch:     make(chan Event, 4096),
	}
	p.wg.Add(1)
	go p.loop()
	return p
}

func (p *HTTPPublisher) Publish(e Event) {
	if e.OccurredAt.IsZero() {
		e.OccurredAt = time.Now().UTC()
	}
	select {
	case p.ch <- e:
	default:
		p.log.Warn("analytics buffer full, event dropped", "type", e.Type)
	}
}

func (p *HTTPPublisher) Close() {
	close(p.ch)
	p.wg.Wait()
}

func (p *HTTPPublisher) loop() {
	defer p.wg.Done()
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	batch := make([]Event, 0, 100)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := p.client.Do(ctx, http.MethodPost, "/internal/events", Batch{Events: batch}, nil); err != nil {
			p.log.Warn("send analytics events", "err", err, "count", len(batch))
		}
		batch = batch[:0]
	}

	for {
		select {
		case e, ok := <-p.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, e)
			if len(batch) >= 100 {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

// Noop discards events (used in tests and when ANALYTICS_URL is empty).
type Noop struct{}

func (Noop) Publish(Event) {}
func (Noop) Close()        {}

// New picks the HTTP publisher when an analytics URL is configured.
func New(analyticsURL, internalToken string, log *slog.Logger) Publisher {
	if analyticsURL == "" {
		return Noop{}
	}
	return NewHTTPPublisher(analyticsURL, internalToken, log)
}
