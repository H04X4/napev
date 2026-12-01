package config

import "napev/pkg/config"

type Config struct {
	HTTPAddr      string
	JWTSecret     string
	InternalToken string

	AuthURL       string
	BillingURL    string
	GenerationURL string
	AnalyticsURL  string
	NotifyURL     string

	CORSOrigins []string
	TrustProxy  bool
	RateRPS     float64
	RateBurst   int
}

func Load() (Config, error) {
	var env config.Env
	cfg := Config{
		HTTPAddr:      env.String("HTTP_ADDR", ":8080"),
		JWTSecret:     env.Required("JWT_SECRET"),
		InternalToken: env.Required("INTERNAL_TOKEN"),
		AuthURL:       env.Required("AUTH_URL"),
		BillingURL:    env.Required("BILLING_URL"),
		GenerationURL: env.Required("GENERATION_URL"),
		AnalyticsURL:  env.Required("ANALYTICS_URL"),
		NotifyURL:     env.Required("NOTIFY_URL"),
		CORSOrigins:   env.List("CORS_ORIGINS", []string{"http://localhost:5173", "http://localhost:3000"}),
		TrustProxy:    env.Bool("TRUST_PROXY", false),
		RateRPS:       float64(env.Int("RATE_LIMIT_RPS", 20)),
		RateBurst:     env.Int("RATE_LIMIT_BURST", 60),
	}
	return cfg, env.Err()
}
