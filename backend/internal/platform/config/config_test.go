package config_test

import (
	"log/slog"
	"strings"
	"testing"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/config"
)

func envFrom(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

const validTestSecret = "0123456789abcdef0123456789abcdef"

func TestLoad_Defaults(t *testing.T) {
	cfg, err := config.Load(envFrom(map[string]string{
		"UNITRACK_DATABASE_URL": "postgres://u:p@h/db",
		"UNITRACK_JWT_SECRET":   validTestSecret,
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q, ожидалось :8080", cfg.HTTPAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v, ожидалось info", cfg.LogLevel)
	}
	if cfg.Env != "production" {
		t.Errorf("Env = %q, ожидалось production", cfg.Env)
	}
	if !cfg.CookieSecure {
		t.Errorf("CookieSecure = false, ожидалось true в production")
	}
	if cfg.DatabaseURL != "postgres://u:p@h/db" {
		t.Errorf("DatabaseURL = %q", cfg.DatabaseURL)
	}
}

func TestLoad_ProductionRequiresStrongJWTSecret(t *testing.T) {
	for _, secret := range []string{
		"",
		"short",
		"change-me-jwt-secret",
		"dev-insecure-jwt-secret-change-in-production",
	} {
		_, err := config.Load(envFrom(map[string]string{
			"UNITRACK_DATABASE_URL": "postgres://u:p@h/db",
			"UNITRACK_ENV":          "production",
			"UNITRACK_JWT_SECRET":   secret,
		}))
		if err == nil || !strings.Contains(err.Error(), "UNITRACK_JWT_SECRET") {
			t.Fatalf("ожидалась ошибка UNITRACK_JWT_SECRET для %q, получено %v", secret, err)
		}
	}

	devCfg, err := config.Load(envFrom(map[string]string{
		"UNITRACK_DATABASE_URL": "postgres://u:p@h/db",
		"UNITRACK_ENV":          "development",
	}))
	if err != nil {
		t.Fatalf("development config unexpected error: %v", err)
	}
	if devCfg.CookieSecure || devCfg.JWTSecret == "" {
		t.Fatalf("unexpected development defaults: %+v", devCfg)
	}
}

func TestLoad_MissingDatabaseURL(t *testing.T) {
	_, err := config.Load(envFrom(nil))
	if err == nil || !strings.Contains(err.Error(), "UNITRACK_DATABASE_URL") {
		t.Fatalf("ожидалась ошибка про UNITRACK_DATABASE_URL, получено %v", err)
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	_, err := config.Load(envFrom(map[string]string{
		"UNITRACK_DATABASE_URL": "postgres://u:p@h/db",
		"UNITRACK_LOG_LEVEL":    "loud",
	}))
	if err == nil || !strings.Contains(err.Error(), "UNITRACK_LOG_LEVEL") {
		t.Fatalf("ожидалась ошибка про UNITRACK_LOG_LEVEL, получено %v", err)
	}
}

func TestLoad_InvalidEnv(t *testing.T) {
	_, err := config.Load(envFrom(map[string]string{
		"UNITRACK_DATABASE_URL": "postgres://u:p@h/db",
		"UNITRACK_ENV":          "staging",
	}))
	if err == nil || !strings.Contains(err.Error(), "UNITRACK_ENV") {
		t.Fatalf("ожидалась ошибка про UNITRACK_ENV, получено %v", err)
	}
}

func TestLoad_ReportsAllProblemsAtOnce(t *testing.T) {
	_, err := config.Load(envFrom(map[string]string{"UNITRACK_LOG_LEVEL": "loud"}))
	if err == nil {
		t.Fatal("ожидалась ошибка")
	}
	msg := err.Error()
	if !strings.Contains(msg, "UNITRACK_DATABASE_URL") || !strings.Contains(msg, "UNITRACK_LOG_LEVEL") {
		t.Fatalf("ожидались обе проблемы в одной ошибке, получено %q", msg)
	}
}
