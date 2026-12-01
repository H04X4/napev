package provider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"napev/services/auth/internal/domain"
)

// VK verifies VK ID (OAuth 2.1) access tokens via the user_info endpoint.
// A token issued for another app is rejected by VK because it is bound to client_id.
type VK struct {
	ClientID string
	BaseURL  string // https://id.vk.ru
}

func NewVK(clientID string) *VK {
	return &VK{ClientID: clientID, BaseURL: "https://id.vk.ru"}
}

type vkUserInfo struct {
	User *struct {
		UserID    flexString `json:"user_id"`
		FirstName string     `json:"first_name"`
		LastName  string     `json:"last_name"`
		Avatar    string     `json:"avatar"`
		Email     string     `json:"email"`
	} `json:"user"`
	Error            string `json:"error"`
	ErrorDescription string `json:"error_description"`
}

func (v *VK) Verify(ctx context.Context, accessToken string) (domain.ExternalIdentity, error) {
	if v.ClientID == "" {
		return domain.ExternalIdentity{}, domain.ErrProviderDisabled
	}
	form := url.Values{
		"access_token": {accessToken},
		"client_id":    {v.ClientID},
	}
	endpoint := v.BaseURL + "/oauth2/user_info?client_id=" + url.QueryEscape(v.ClientID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return domain.ExternalIdentity{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := httpClient.Do(req)
	if err != nil {
		return domain.ExternalIdentity{}, fmt.Errorf("vk user_info: %w", err)
	}
	defer resp.Body.Close()

	var body vkUserInfo
	if err := readJSON(resp, &body); err != nil {
		return domain.ExternalIdentity{}, err
	}
	if body.Error != "" || body.User == nil || body.User.UserID == "" {
		return domain.ExternalIdentity{}, fmt.Errorf("%w: vk: %s %s", domain.ErrProviderRejected, body.Error, body.ErrorDescription)
	}
	return domain.ExternalIdentity{
		Provider:   domain.ProviderVK,
		ExternalID: string(body.User.UserID),
		FirstName:  body.User.FirstName,
		LastName:   body.User.LastName,
		Email:      body.User.Email,
		AvatarURL:  body.User.Avatar,
	}, nil
}
