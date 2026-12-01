package config

import (
	"time"

	"napev/pkg/config"
)

type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	InternalToken string
	BillingURL    string
	AnalyticsURL  string
	NotifyURL     string
	MediaDir      string

	LyricsProvider string // template

	BoppyBaseURL    string
	BoppyModel      string
	BoppyBPM        int
	SongDurationSec int

	WorkerConcurrency int
	PollInterval      time.Duration
	GenerationTimeout time.Duration
	MaxActivePerUser  int
}

func Load() (Config, error) {
	var env config.Env
	cfg := Config{
		HTTPAddr:      env.String("HTTP_ADDR", ":8083"),
		DatabaseURL:   env.Required("DATABASE_URL"),
		InternalToken: env.Required("INTERNAL_TOKEN"),
		BillingURL:    env.Required("BILLING_URL"),
		AnalyticsURL:  env.String("ANALYTICS_URL", ""),
		NotifyURL:     env.String("NOTIFY_URL", ""),
		MediaDir:      env.String("MEDIA_DIR", "./data/media"),

		LyricsProvider: env.String("LYRICS_PROVIDER", "template"),

		BoppyBaseURL:    env.String("BOPPY_BASE_URL", "https://boppy.me"),
		BoppyModel:      env.String("BOPPY_MODEL", "AceStep_1_5_XL_Turbo_INT8"),
		BoppyBPM:        env.Int("BOPPY_BPM", 120),
		SongDurationSec: env.Int("SONG_DURATION_SEC", 120),

		WorkerConcurrency: env.Int("WORKER_CONCURRENCY", 4),
		PollInterval:      env.Duration("POLL_INTERVAL", 10*time.Second),
		GenerationTimeout: env.Duration("GENERATION_TIMEOUT", 25*time.Minute),
		MaxActivePerUser:  env.Int("MAX_ACTIVE_PER_USER", 2),
	}
	return cfg, env.Err()
}
