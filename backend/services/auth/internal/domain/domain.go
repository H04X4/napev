// Package domain holds the auth service entities and errors.
package domain

import (
	"errors"
	"time"
)

type Provider string

const (
	ProviderVK     Provider = "vk"
	ProviderYandex Provider = "yandex"
)

type User struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"display_name"`
	FirstName   string    `json:"first_name"`
	LastName    string    `json:"last_name"`
	Email       string    `json:"email"`
	AvatarURL   string    `json:"avatar_url"`
	Providers   []string  `json:"providers"`
	CreatedAt   time.Time `json:"created_at"`
}

// ExternalIdentity is what a sign-in provider tells us about the person.
type ExternalIdentity struct {
	Provider   Provider
	ExternalID string
	FirstName  string
	LastName   string
	Email      string
	AvatarURL  string
}

func (e ExternalIdentity) DisplayName() string {
	switch {
	case e.FirstName != "" && e.LastName != "":
		return e.FirstName + " " + e.LastName
	case e.FirstName != "":
		return e.FirstName
	default:
		return e.LastName
	}
}

type Admin struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
}

type RefreshToken struct {
	Hash       string
	UserID     string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *string
}

var (
	ErrNotFound           = errors.New("not found")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrProviderRejected   = errors.New("provider rejected token")
	ErrProviderDisabled   = errors.New("provider disabled")
	ErrRefreshInvalid     = errors.New("refresh token invalid")
	ErrRefreshReused      = errors.New("refresh token reused")
	ErrTooManyAttempts    = errors.New("too many attempts")
)
