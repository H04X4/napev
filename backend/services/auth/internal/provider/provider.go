// Package provider verifies access tokens issued by VK ID and Yandex ID.
//
// The mobile app signs in with the official SDK and sends us the provider's
// access token. We never trust profile data from the app: each verifier asks
// the provider who the token belongs to.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"napev/services/auth/internal/domain"
)

type Verifier interface {
	Verify(ctx context.Context, accessToken string) (domain.ExternalIdentity, error)
}

var httpClient = &http.Client{Timeout: 10 * time.Second}

func readJSON(resp *http.Response, dst any) error {
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("decode provider response (status %d): %w", resp.StatusCode, err)
	}
	return nil
}

// flexString accepts both JSON strings and numbers (VK returns ids either way).
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*f = flexString(s)
		return nil
	}
	if string(b) == "null" {
		return nil
	}
	*f = flexString(strings.TrimSpace(string(b)))
	return nil
}
