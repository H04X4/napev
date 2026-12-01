// Package clients calls other services.
package clients

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"napev/pkg/httpx"
)

// Erasers delete what other services keep about a person: songs and notifications.
type Erasers struct {
	generation *httpx.Client
	notify     *httpx.Client // nil when the notify service isn't configured
}

func NewErasers(generationURL, notifyURL, internalToken string) *Erasers {
	e := &Erasers{generation: httpx.NewClient(generationURL, internalToken, 30*time.Second)}
	if notifyURL != "" {
		e.notify = httpx.NewClient(notifyURL, internalToken, 15*time.Second)
	}
	return e
}

func (e *Erasers) EraseUser(ctx context.Context, userID string) error {
	path := url.PathEscape(userID)
	if err := e.generation.Do(ctx, http.MethodDelete, "/internal/users/"+path+"/songs", nil, nil); err != nil {
		return err
	}
	if e.notify != nil {
		return e.notify.Do(ctx, http.MethodDelete, "/internal/users/"+path, nil, nil)
	}
	return nil
}
