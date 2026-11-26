package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

const (
	defaultHealthBarTimeout       = 24 * time.Hour
	defaultHealthBarCheckInterval = time.Hour
)

// config is the process configuration, read from the environment.
type config struct {
	DatabaseURL   string
	CookieSecure  bool
	AdminUsername string
	AdminPassword string

	// GoogleBooksAPIKey is optional; without it Google Books is queried
	// anonymously (and is subject to a much tighter quota).
	GoogleBooksAPIKey string

	// HealthBarTimeout is the inactivity period after which a health bar
	// loses one point; HealthBarCheckInterval is how often the decay job runs.
	HealthBarTimeout       time.Duration
	HealthBarCheckInterval time.Duration
}

func loadConfig() (config, error) { return configFrom(os.Getenv) }

// configFrom builds the configuration from getenv (os.Getenv in production).
func configFrom(getenv func(string) string) (config, error) {
	cfg := config{
		DatabaseURL:   getenv("DATABASE_URL"),
		AdminUsername: getenv("ADMIN_USERNAME"),
		AdminPassword: getenv("ADMIN_PASSWORD"),

		GoogleBooksAPIKey: getenv("GOOGLE_BOOKS_API_KEY"),
	}
	if v := getenv("COOKIE_SECURE"); v != "" {
		secure, err := strconv.ParseBool(v)
		if err != nil {
			return config{}, fmt.Errorf("COOKIE_SECURE: %w", err)
		}
		cfg.CookieSecure = secure
	}

	var err error
	if cfg.HealthBarTimeout, err = positiveDuration(getenv, "HEALTH_BAR_TIMEOUT", defaultHealthBarTimeout); err != nil {
		return config{}, err
	}
	if cfg.HealthBarCheckInterval, err = positiveDuration(getenv, "HEALTH_BAR_CHECK_INTERVAL", defaultHealthBarCheckInterval); err != nil {
		return config{}, err
	}
	return cfg, nil
}

// positiveDuration reads a Go duration ("24h", "90m") from the variable name,
// or returns def when it is unset or empty. Zero and negative values are
// rejected.
func positiveDuration(getenv func(string) string, name string, def time.Duration) (time.Duration, error) {
	raw := getenv(name)
	if raw == "" {
		return def, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("%s: must be a duration such as 24h or 90m: %w", name, err)
	}
	if d <= 0 {
		return 0, fmt.Errorf("%s: must be greater than zero, got %s", name, d)
	}
	return d, nil
}
