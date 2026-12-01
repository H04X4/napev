package config

import "napev/pkg/config"

type Config struct {
	HTTPAddr      string
	DatabaseURL   string
	InternalToken string
}

func Load() (Config, error) {
	var env config.Env
	cfg := Config{
		HTTPAddr:      env.String("HTTP_ADDR", ":8085"),
		DatabaseURL:   env.Required("DATABASE_URL"),
		InternalToken: env.Required("INTERNAL_TOKEN"),
	}
	return cfg, env.Err()
}
