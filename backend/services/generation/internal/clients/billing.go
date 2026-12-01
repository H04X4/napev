// Package clients calls other services.
package clients

import (
	"context"
	"errors"
	"net/http"
	"time"

	"napev/pkg/httpx"
	"napev/services/generation/internal/domain"
)

type Billing struct {
	client *httpx.Client
}

func NewBilling(baseURL, internalToken string) *Billing {
	return &Billing{client: httpx.NewClient(baseURL, internalToken, 10*time.Second)}
}

type quotaRequest struct {
	UserID       string `json:"user_id,omitempty"`
	GenerationID string `json:"generation_id"`
}

// Reserve takes one generation from the user's daily free limit or paid credits.
func (b *Billing) Reserve(ctx context.Context, userID, generationID string) (string, error) {
	var resp struct {
		Source string `json:"source"`
	}
	err := b.client.Do(ctx, http.MethodPost, "/internal/quota/reserve", quotaRequest{UserID: userID, GenerationID: generationID}, &resp)
	var apiErr *httpx.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusPaymentRequired {
		return "", domain.ErrQuotaExceeded
	}
	return resp.Source, err
}

func (b *Billing) Commit(ctx context.Context, generationID string) error {
	return b.client.Do(ctx, http.MethodPost, "/internal/quota/commit", quotaRequest{GenerationID: generationID}, nil)
}

func (b *Billing) Release(ctx context.Context, generationID string) error {
	return b.client.Do(ctx, http.MethodPost, "/internal/quota/release", quotaRequest{GenerationID: generationID}, nil)
}
