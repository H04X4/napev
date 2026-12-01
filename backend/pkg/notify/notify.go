// Package notify tells the notify service about things the person should hear about:
// a song is ready, a payment went through. Sending never blocks a request; a failed
// delivery is retried a few times and then logged.
package notify

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"napev/pkg/httpx"
)

// Kinds of automatic notifications. The notify service owns the wording.
const (
	KindSongReady        = "song_ready"
	KindSongFailed       = "song_failed"
	KindPaymentSucceeded = "payment_succeeded"
)

// Notification is the payload of POST /internal/notifications.
type Notification struct {
	UserID string            `json:"user_id"`
	Kind   string            `json:"kind"`
	Ref    string            `json:"ref"` // song or purchase id; a repeat with the same ref is ignored
	Data   map[string]string `json:"data,omitempty"`
}

type Sender interface {
	Send(n Notification)
	Close()
}

// New returns an HTTP sender, or a no-op one when the notify URL is empty.
func New(notifyURL, internalToken string, log *slog.Logger) Sender {
	if notifyURL == "" {
		return Noop{}
	}
	s := &httpSender{
		client: httpx.NewClient(notifyURL, internalToken, 5*time.Second),
		log:    log,
		ch:     make(chan Notification, 1024),
	}
	s.wg.Add(1)
	go s.loop()
	return s
}

type httpSender struct {
	client *httpx.Client
	log    *slog.Logger
	ch     chan Notification
	wg     sync.WaitGroup
}

func (s *httpSender) Send(n Notification) {
	select {
	case s.ch <- n:
	default:
		s.log.Warn("notify buffer full, notification dropped", "kind", n.Kind, "user_id", n.UserID)
	}
}

// Close delivers what is queued and stops.
func (s *httpSender) Close() {
	close(s.ch)
	s.wg.Wait()
}

func (s *httpSender) loop() {
	defer s.wg.Done()
	for n := range s.ch {
		var err error
		for attempt := 0; attempt < 3; attempt++ {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			err = s.client.Do(ctx, http.MethodPost, "/internal/notifications", n, nil)
			cancel()
			if err == nil {
				break
			}
			time.Sleep(time.Duration(attempt+1) * time.Second)
		}
		if err != nil {
			s.log.Warn("send notification", "err", err, "kind", n.Kind, "user_id", n.UserID)
		}
	}
}

// Noop discards notifications (tests, or no notify service configured).
type Noop struct{}

func (Noop) Send(Notification) {}
func (Noop) Close()            {}
