package config

import (
	"time"

	"napev/pkg/config"
)

type Config struct {
	HTTPAddr        string
	DatabaseURL     string
	JWTSecret       string
	InternalToken   string
	AnalyticsURL    string
	GenerationURL   string // songs are erased there when an account is deleted
	NotifyURL       string // and notifications there
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	AdminTokenTTL   time.Duration

	VKClientID     string
	YandexClientID string

	AdminEmail    string
	AdminPassword string
}

func Load() (Config, error) {
	var env config.Env
	cfg := Config{
		HTTPAddr:        env.String("HTTP_ADDR", ":8081"),
		DatabaseURL:     env.Required("DATABASE_URL"),
		JWTSecret:       env.Required("JWT_SECRET"),
		InternalToken:   env.Required("INTERNAL_TOKEN"),
		AnalyticsURL:    env.String("ANALYTICS_URL", ""),
		GenerationURL:   env.Required("GENERATION_URL"),
		NotifyURL:       env.String("NOTIFY_URL", ""),
		AccessTokenTTL:  env.Duration("ACCESS_TOKEN_TTL", time.Hour),
		RefreshTokenTTL: env.Duration("REFRESH_TOKEN_TTL", 60*24*time.Hour),
		AdminTokenTTL:   env.Duration("ADMIN_TOKEN_TTL", 12*time.Hour),
		VKClientID:      env.String("VK_CLIENT_ID", ""),
		YandexClientID:  env.String("YANDEX_CLIENT_ID", ""),
		AdminEmail:      env.String("ADMIN_EMAIL", ""),
		AdminPassword:   env.String("ADMIN_PASSWORD", ""),
	}
	return cfg, env.Err()
}
