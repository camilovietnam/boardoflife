package main

import (
	"strings"
	"testing"
	"time"
)

func env(vars map[string]string) func(string) string {
	return func(k string) string { return vars[k] }
}

func TestConfigHealthBarDefaults(t *testing.T) {
	cfg, err := configFrom(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HealthBarTimeout != 24*time.Hour || cfg.HealthBarCheckInterval != time.Hour {
		t.Fatalf("defaults = %v / %v", cfg.HealthBarTimeout, cfg.HealthBarCheckInterval)
	}
}

func TestConfigHealthBarParsing(t *testing.T) {
	cfg, err := configFrom(env(map[string]string{
		"HEALTH_BAR_TIMEOUT":        "90m",
		"HEALTH_BAR_CHECK_INTERVAL": "10s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HealthBarTimeout != 90*time.Minute || cfg.HealthBarCheckInterval != 10*time.Second {
		t.Fatalf("parsed = %v / %v", cfg.HealthBarTimeout, cfg.HealthBarCheckInterval)
	}
}

func TestConfigHealthBarRejectsBadValues(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"HEALTH_BAR_TIMEOUT", "soon"},
		{"HEALTH_BAR_TIMEOUT", "24"}, // unit is mandatory
		{"HEALTH_BAR_TIMEOUT", "0s"},
		{"HEALTH_BAR_TIMEOUT", "-1h"},
		{"HEALTH_BAR_CHECK_INTERVAL", "every hour"},
		{"HEALTH_BAR_CHECK_INTERVAL", "0"},
		{"HEALTH_BAR_CHECK_INTERVAL", "-5m"},
	} {
		_, err := configFrom(env(map[string]string{tc.name: tc.value}))
		if err == nil || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("%s=%q: err = %v, want an error naming the variable", tc.name, tc.value, err)
		}
	}
}

func TestConfigErrorsDoNotLeakSecrets(t *testing.T) {
	_, err := configFrom(env(map[string]string{
		"ADMIN_PASSWORD":     "s3cret-value",
		"DATABASE_URL":       "postgres://u:p4ss@db/x",
		"HEALTH_BAR_TIMEOUT": "bad",
	}))
	if err == nil || strings.Contains(err.Error(), "s3cret-value") || strings.Contains(err.Error(), "p4ss") {
		t.Fatalf("err = %v", err)
	}
}
