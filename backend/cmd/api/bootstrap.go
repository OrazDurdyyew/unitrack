package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

// ensureBootstrapAdmin создаёт первого администратора системы, если таблица users пуста
// и заданы UNITRACK_BOOTSTRAP_ADMIN_USER / UNITRACK_BOOTSTRAP_ADMIN_PASSWORD (или в dev-режиме).
func ensureBootstrapAdmin(ctx context.Context, log *slog.Logger, pool *pgxpool.Pool, env string, getenv func(string) string) error {
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&count); err != nil {
		return fmt.Errorf("проверка наличия пользователей: %w", err)
	}
	if count > 0 {
		return nil
	}

	username := getenv("UNITRACK_BOOTSTRAP_ADMIN_USER")
	password := getenv("UNITRACK_BOOTSTRAP_ADMIN_PASSWORD")
	if username == "" && env == "development" {
		username = "admin"
	}
	if password == "" && env == "development" {
		password = "Unitrack2026!"
	}
	if username == "" || password == "" {
		return nil
	}

	hash, err := platformauth.HashPassword(password)
	if err != nil {
		return fmt.Errorf("хеширование пароля bootstrap-администратора: %w", err)
	}

	_, err = pool.Exec(ctx, `
		INSERT INTO users (username, password_hash, full_name, role, must_change_password)
		VALUES ($1, $2, 'Администратор системы', 'admin', false)
		ON CONFLICT (username) DO NOTHING
	`, username, hash)
	if err != nil {
		return fmt.Errorf("создание bootstrap-администратора: %w", err)
	}
	log.Info("создан начальный администратор системы", "username", username)
	return nil
}
