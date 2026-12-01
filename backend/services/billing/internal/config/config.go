package config

import "napev/pkg/config"

type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	InternalToken string
	AnalyticsURL  string
	NotifyURL     string

	// PublicBaseURL is how the outside world reaches the gateway, e.g. https://maxinternet.fun.
	PublicBaseURL string
	// AppReturnURL is the deep link that brings the person back to the app after paying.
	AppReturnURL string

	PaymentProvider string // yoomoney | yookassa; empty turns payments off

	YooKassaShopID    string
	YooKassaSecretKey string

	// YooMoney (personal wallet). The wallet and a read-only token are normally
	// connected from the admin panel; env values override the database.
	YooMoneyClientID           string
	YooMoneyClientSecret       string
	YooMoneyWallet             string
	YooMoneyAccessToken        string
	YooMoneyNotificationSecret string

	// SecretKey encrypts secrets stored in the database; defaults to INTERNAL_TOKEN.
	SecretKey string
}

func Load() (Config, error) {
	var env config.Env
	cfg := Config{
		HTTPAddr:        env.String("HTTP_ADDR", "127.0.0.1:8082"),
		DatabaseURL:     env.Required("DATABASE_URL"),
		InternalToken:   env.Required("INTERNAL_TOKEN"),
		AnalyticsURL:    env.String("ANALYTICS_URL", ""),
		NotifyURL:       env.String("NOTIFY_URL", ""),
		PublicBaseURL:   env.String("PUBLIC_BASE_URL", "http://localhost:8080"),
		AppReturnURL:    env.String("APP_RETURN_URL", "napev://payment"),
		PaymentProvider: env.String("PAYMENT_PROVIDER", ""),

		YooKassaShopID:    env.String("YOOKASSA_SHOP_ID", ""),
		YooKassaSecretKey: env.String("YOOKASSA_SECRET_KEY", ""),

		YooMoneyClientID:           env.String("YOOMONEY_CLIENT_ID", ""),
		YooMoneyClientSecret:       env.String("YOOMONEY_CLIENT_SECRET", ""),
		YooMoneyWallet:             env.String("YOOMONEY_WALLET", ""),
		YooMoneyAccessToken:        env.String("YOOMONEY_ACCESS_TOKEN", ""),
		YooMoneyNotificationSecret: env.String("YOOMONEY_NOTIFICATION_SECRET", ""),
		SecretKey:                  env.String("BILLING_SECRET_KEY", ""),
	}
	if cfg.SecretKey == "" {
		cfg.SecretKey = cfg.InternalToken
	}
	if cfg.PaymentProvider == "yookassa" {
		env.Required("YOOKASSA_SHOP_ID")
		env.Required("YOOKASSA_SECRET_KEY")
	}
	return cfg, env.Err()
}
