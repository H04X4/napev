// Package config reads service settings from environment variables.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Env collects missing required variables so a service can report all of them at once.
type Env struct {
	missing []string
}

func (e *Env) String(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func (e *Env) Required(key string) string {
	v := e.String(key, "")
	if v == "" {
		e.missing = append(e.missing, key)
	}
	return v
}

func (e *Env) Int(key string, fallback int) int {
	v := e.String(key, "")
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		e.missing = append(e.missing, key+" (invalid int)")
		return fallback
	}
	return n
}

func (e *Env) Bool(key string, fallback bool) bool {
	v := e.String(key, "")
	if v == "" {
		return fallback
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		e.missing = append(e.missing, key+" (invalid bool)")
		return fallback
	}
	return b
}

func (e *Env) Duration(key string, fallback time.Duration) time.Duration {
	v := e.String(key, "")
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		e.missing = append(e.missing, key+" (invalid duration)")
		return fallback
	}
	return d
}

func (e *Env) List(key string, fallback []string) []string {
	v := e.String(key, "")
	if v == "" {
		return fallback
	}
	var out []string
	for _, part := range strings.Split(v, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Err returns an error listing every missing or malformed variable.
func (e *Env) Err() error {
	if len(e.missing) == 0 {
		return nil
	}
	return fmt.Errorf("config: missing or invalid env: %s", strings.Join(e.missing, ", "))
}
