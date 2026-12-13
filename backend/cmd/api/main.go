// Команда api — HTTP-сервер UniTrack.
//
// Запуск: переменные окружения UNITRACK_* (см. internal/platform/config).
// Запуск с флагом -healthcheck делает запрос к собственному /api/v1/ready и завершается
// с кодом 0 или 1 — так docker compose проверяет здоровье контейнера без curl.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
	_ "time/tzdata"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api"
	"github.com/OrazDurdyyew/unitrack/backend/internal/apk"
	"github.com/OrazDurdyyew/unitrack/backend/internal/audit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/calendar"
	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	"github.com/OrazDurdyyew/unitrack/backend/internal/health"
	"github.com/OrazDurdyyew/unitrack/backend/internal/notifications"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/config"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/db"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/idempotency"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/ratelimit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	syncpkg "github.com/OrazDurdyyew/unitrack/backend/internal/sync"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

// version подставляется при сборке: -ldflags "-X main.version=..."
var version = "dev"

const (
	exitOK       = 0
	exitRuntime  = 1
	exitConfig   = 2
	shutdownWait = 10 * time.Second
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "проверить /api/v1/ready запущенного сервера и выйти")
	flag.Parse()

	if *healthcheck {
		os.Exit(runHealthcheck(os.Getenv))
	}
	os.Exit(run(context.Background(), os.Getenv))
}

func run(ctx context.Context, getenv func(string) string) int {
	cfg, err := config.Load(getenv)
	if err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("сервер не запущен", "err", err)
		return exitConfig
	}

	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))
	slog.SetDefault(log)
	log.Info("запуск", "version", version, "env", cfg.Env, "addr", cfg.HTTPAddr)

	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("подключение к базе данных", "err", err)
		return exitRuntime
	}
	defer pool.Close()

	if migrateOnStart(getenv) {
		if err := db.Migrate(ctx, pool); err != nil {
			log.Error("миграции", "err", err)
			return exitRuntime
		}
		log.Info("миграции применены")
	}

	if err := ensureBootstrapAdmin(ctx, log, pool, cfg.Env, getenv); err != nil {
		log.Error("инициализация администратора", "err", err)
		return exitRuntime
	}

	settingsSvc := settings.NewService(pool)
	if err := settingsSvc.SyncRolePermissions(ctx); err != nil {
		log.Error("загрузка переопределений прав ролей", "err", err)
		return exitRuntime
	}

	notifSvc := notifications.NewService(pool)
	syncSvc := syncpkg.NewService(pool)
	apkSvc := apk.NewService(pool)
	tokenManager := platformauth.NewTokenManager(cfg.JWTSecret)
	apiServer := api.NewServer(api.Dependencies{
		CookieSecure:   cfg.CookieSecure,
		Health:         health.New(version, pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tokenManager),
		Users:          users.NewService(users.NewRepo(pool)),
		Structure:      structure.NewService(pool),
		Students:       students.NewService(pool),
		Reasons:        reasons.NewService(pool),
		Calendar:       calendar.NewService(pool),
		Reports:        reports.NewService(pool),
		ChangeRequests: changerequests.NewService(pool),
		Notifications:  notifSvc,
		Analytics:      analytics.NewService(pool),
		Audit:          audit.NewService(pool),
		Settings:       settingsSvc,
		Sync:           syncSvc,
		APK:            apkSvc,
	})

	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		_ = notifSvc.RunScheduledMaintenance(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := notifSvc.RunScheduledMaintenance(ctx); err != nil {
					log.Error("фоновая задача напоминаний", "err", err)
				}
			}
		}
	}()

	apiLimiter := ratelimit.New(60, time.Second)
	handler := httpserver.NewRouter(
		log,
		apiServer,
		apk.EnforceMinVersion(apkSvc.MinVersionCode),
		platformauth.OptionalAuth(tokenManager),
		platformauth.EnforcePasswordChange(func(c context.Context, userID string) (bool, error) {
			var required bool
			if err := pool.QueryRow(c, `SELECT must_change_password FROM users WHERE id = $1`, userID).Scan(&required); err != nil {
				return false, nil
			}
			return required, nil
		}),
		ratelimit.Middleware(apiLimiter, func(r *http.Request) string {
			if claims, ok := platformauth.ClaimsFromContext(r.Context()); ok && claims.Subject != "" {
				return "user:" + claims.Subject
			}
			return "ip:" + ratelimit.ClientIP(r)
		}),
		idempotency.Middleware(idempotency.NewPGStore(pool)),
	)

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      120 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Info("слушаю", "addr", cfg.HTTPAddr)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Error("HTTP-сервер", "err", err)
			return exitRuntime
		}
	case <-ctx.Done():
		log.Info("получен сигнал остановки")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownWait)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("остановка HTTP-сервера", "err", err)
		return exitRuntime
	}
	log.Info("остановлен")
	return exitOK
}

// migrateOnStart — UNITRACK_MIGRATE_ON_START, по умолчанию true.
func migrateOnStart(getenv func(string) string) bool {
	raw := getenv("UNITRACK_MIGRATE_ON_START")
	if raw == "" {
		return true
	}
	v, err := strconv.ParseBool(raw)
	return err != nil || v
}

// runHealthcheck обращается к собственному /ready. Адрес берётся из UNITRACK_HTTP_ADDR.
func runHealthcheck(getenv func(string) string) int {
	addr := getenv("UNITRACK_HTTP_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck: некорректный UNITRACK_HTTP_ADDR:", err)
		return exitConfig
	}
	if host == "" {
		host = "127.0.0.1"
	}
	url := "http://" + net.JoinHostPort(host, port) + httpserver.BasePath + "/ready"

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return exitRuntime
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return exitRuntime
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: статус", res.StatusCode)
		return exitRuntime
	}
	return exitOK
}
