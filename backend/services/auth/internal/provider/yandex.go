package provider

import (
	"context"
	"fmt"
	"net/http"

	"napev/services/auth/internal/domain"
)

// Yandex verifies Yandex ID OAuth tokens via login.yandex.ru/info and checks
// that the token was issued to our application.
type Yandex struct {
	ClientID string
	BaseURL  string // https://login.yandex.ru
}

func NewYandex(clientID string) *Yandex {
	return &Yandex{ClientID: clientID, BaseURL: "https://login.yandex.ru"}
}

type yandexInfo struct {
	ID              flexString `json:"id"`
	ClientID        string     `json:"client_id"`
	FirstName       string     `json:"first_name"`
	LastName        string     `json:"last_name"`
	DisplayName     string     `json:"display_name"`
	DefaultEmail    string     `json:"default_email"`
	DefaultAvatarID string     `json:"default_avatar_id"`
	IsAvatarEmpty   bool       `json:"is_avatar_empty"`
}

func (y *Yandex) Verify(ctx context.Context, accessToken string) (domain.ExternalIdentity, error) {
	if y.ClientID == "" {
		return domain.ExternalIdentity{}, domain.ErrProviderDisabled
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, y.BaseURL+"/info?format=json", nil)
	if err != nil {
		return domain.ExternalIdentity{}, err
	}
	req.Header.Set("Authorization", "OAuth "+accessToken)

	resp, err := httpClient.Do(req)
	if err != nil {
		return domain.ExternalIdentity{}, fmt.Errorf("yandex info: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return domain.ExternalIdentity{}, fmt.Errorf("%w: yandex: unauthorized", domain.ErrProviderRejected)
	}
	var info yandexInfo
	if err := readJSON(resp, &info); err != nil {
		return domain.ExternalIdentity{}, err
	}
	if info.ID == "" {
		return domain.ExternalIdentity{}, fmt.Errorf("%w: yandex: empty id", domain.ErrProviderRejected)
	}
	if info.ClientID != y.ClientID {
		return domain.ExternalIdentity{}, fmt.Errorf("%w: yandex: token issued to another app", domain.ErrProviderRejected)
	}

	identity := domain.ExternalIdentity{
		Provider:   domain.ProviderYandex,
		ExternalID: string(info.ID),
		FirstName:  info.FirstName,
		LastName:   info.LastName,
		Email:      info.DefaultEmail,
	}
	if identity.FirstName == "" && identity.LastName == "" {
		identity.FirstName = info.DisplayName
	}
	if !info.IsAvatarEmpty && info.DefaultAvatarID != "" {
		identity.AvatarURL = "https://avatars.yandex.net/get-yapic/" + info.DefaultAvatarID + "/islands-200"
	}
	return identity, nil
}
