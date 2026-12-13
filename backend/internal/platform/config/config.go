// Package config читает настройки сервера из переменных окружения.
//
// Все переменные имеют префикс UNITRACK_. Ошибки собираются и возвращаются
// одной ошибкой, чтобы администратор увидел сразу все проблемы, а не по одной.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

// Config — настройки процесса API. Единственное «глобальное» состояние сервера.
type Config struct {
	// HTTPAddr — адрес, на котором слушает HTTP-сервер. UNITRACK_HTTP_ADDR, по умолчанию ":8080".
	HTTPAddr string
	// DatabaseURL — строка подключения к PostgreSQL. UNITRACK_DATABASE_URL, обязательна.
	DatabaseURL string
	// LogLevel — уровень логов. UNITRACK_LOG_LEVEL: debug|info|warn|error, по умолчанию info.
	LogLevel slog.Level
	// Env — окружение. UNITRACK_ENV: development|production, по умолчанию production.
	Env string
	// JWTSecret — секрет для подписи access-токенов (HS256). UNITRACK_JWT_SECRET, обязателен в production.
	JWTSecret string
	// CookieSecure — флаг Secure для refresh-cookie. По умолчанию true в production, false в development.
	CookieSecure bool
}

const (
	EnvDevelopment     = "development"
	EnvProduction      = "production"
	defaultDevKey      = "dev-insecure-jwt-secret-change-in-production" // #nosec G101 -- разрешён только для локальной разработки
	minProdSecretBytes = 32
)

// Load читает настройки через getenv (обычно os.Getenv; в тестах — замыкание над map).
func Load(getenv func(string) string) (Config, error) {
	var problems []error
	env := withDefault(getenv("UNITRACK_ENV"), EnvProduction)
	rawSecret := strings.TrimSpace(getenv("UNITRACK_JWT_SECRET"))
	jwtSecret := rawSecret
	if env == EnvDevelopment {
		jwtSecret = withDefault(rawSecret, defaultDevKey)
	}
	cfg := Config{
		HTTPAddr:     withDefault(getenv("UNITRACK_HTTP_ADDR"), ":8080"),
		DatabaseURL:  getenv("UNITRACK_DATABASE_URL"),
		LogLevel:     slog.LevelInfo,
		Env:          env,
		JWTSecret:    jwtSecret,
		CookieSecure: true,
	}

	if cfg.Env == EnvDevelopment {
		cfg.CookieSecure = false
	}
	if cfg.Env == EnvProduction {
		if rawSecret == "" ||
			rawSecret == defaultDevKey ||
			strings.HasPrefix(strings.ToLower(rawSecret), "change-me") ||
			len(rawSecret) < minProdSecretBytes {
			problems = append(problems, fmt.Errorf("UNITRACK_JWT_SECRET: в production обязателен надёжный секрет длиной не менее %d байт", minProdSecretBytes))
		}
	}
	if raw := getenv("UNITRACK_COOKIE_SECURE"); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			problems = append(problems, fmt.Errorf("UNITRACK_COOKIE_SECURE: допустимы true|false, получено %q", raw))
		} else {
			cfg.CookieSecure = v
		}
	}

	if cfg.DatabaseURL == "" {
		problems = append(problems, errors.New("UNITRACK_DATABASE_URL: переменная обязательна"))
	}

	if raw := getenv("UNITRACK_LOG_LEVEL"); raw != "" {
		level, err := parseLogLevel(raw)
		if err != nil {
			problems = append(problems, fmt.Errorf("UNITRACK_LOG_LEVEL: %w", err))
		}
		cfg.LogLevel = level
	}

	if cfg.Env != EnvDevelopment && cfg.Env != EnvProduction {
		problems = append(problems, fmt.Errorf("UNITRACK_ENV: допустимы %q или %q, получено %q", EnvDevelopment, EnvProduction, cfg.Env))
	}

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("конфигурация: %w", errors.Join(problems...))
	}
	return cfg, nil
}

func withDefault(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func parseLogLevel(raw string) (slog.Level, error) {
	switch raw {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("допустимы debug|info|warn|error, получено %q", raw)
	}
}
