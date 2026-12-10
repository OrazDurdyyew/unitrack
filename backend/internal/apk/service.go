// Package apk реализует публикацию, выдачу APK/iOS-релизов и контроль минимальной версии клиента.
package apk

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
)

const (
	// MaxAPKBytes — максимальный размер загружаемого APK (100 МБ).
	MaxAPKBytes = 100 << 20
	// AppVersionHeader — заголовок с числовым version_code мобильного клиента.
	AppVersionHeader = "X-App-Version-Code"
	// AppPlatformHeader — заголовок с платформой мобильного клиента (android или ios).
	AppPlatformHeader = "X-App-Platform"
)

var (
	ErrNotFound   = errors.New("релиз приложения не найден")
	ErrConflict   = errors.New("релиз с таким version_code уже существует")
	ErrValidation = errors.New("ошибка валидации параметров релиза")
	ErrTooLarge   = errors.New("размер файла релиза превышает 100 МБ")
)

type Release struct {
	ID             uuid.UUID
	Platform       string
	VersionCode    int
	VersionName    string
	MinVersionCode int
	DownloadURL    string
	SHA256         string
	ReleaseNotes   string
	FileSizeBytes  int
	PublishedAt    time.Time
}

type DownloadFile struct {
	FileName    string
	VersionName string
	Data        []byte
}

type PublishInput struct {
	Platform       string
	VersionCode    int
	VersionName    string
	MinVersionCode int
	DownloadURL    string
	ReleaseNotes   string
	FileName       string
	FileData       []byte
}

// Service управляет релизами мобильного приложения.
type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func normalizePlatform(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	if p == "" {
		return "android", nil
	}
	if p != "android" && p != "ios" {
		return "", fmt.Errorf("%w: поддерживаются платформы android и ios", ErrValidation)
	}
	return p, nil
}

// Latest возвращает последний активный релиз для указанной платформы.
func (s *Service) Latest(ctx context.Context, platform string) (Release, error) {
	p, err := normalizePlatform(platform)
	if err != nil {
		return Release{}, err
	}
	var r Release
	err = s.pool.QueryRow(ctx, `
		SELECT id, platform, version_code, version_name, min_version_code, download_url, sha256, release_notes, file_size_bytes, published_at
		FROM app_releases
		WHERE platform = $1 AND is_active = true
		ORDER BY version_code DESC
		LIMIT 1
	`, p).Scan(&r.ID, &r.Platform, &r.VersionCode, &r.VersionName, &r.MinVersionCode, &r.DownloadURL, &r.SHA256, &r.ReleaseNotes, &r.FileSizeBytes, &r.PublishedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Release{}, ErrNotFound
	}
	if err != nil {
		return Release{}, fmt.Errorf("чтение актуального релиза: %w", err)
	}
	return r, nil
}

// MinVersionCode возвращает минимально поддерживаемую версию для платформы (или 0, если релизов ещё нет).
func (s *Service) MinVersionCode(ctx context.Context, platform string) (int, error) {
	p, err := normalizePlatform(platform)
	if err != nil {
		return 0, nil
	}
	var minVer int
	err = s.pool.QueryRow(ctx, `
		SELECT min_version_code
		FROM app_releases
		WHERE platform = $1 AND is_active = true
		ORDER BY version_code DESC
		LIMIT 1
	`, p).Scan(&minVer)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("проверка минимальной версии: %w", err)
	}
	return minVer, nil
}

// Publish сохраняет новый релиз (с загруженным APK и/или внешней ссылкой на установку).
func (s *Service) Publish(ctx context.Context, in PublishInput) (Release, error) {
	p, err := normalizePlatform(in.Platform)
	if err != nil {
		return Release{}, err
	}
	vName := strings.TrimSpace(in.VersionName)
	if in.VersionCode < 1 || vName == "" {
		return Release{}, fmt.Errorf("%w: требуются version_code >= 1 и version_name", ErrValidation)
	}
	minVer := in.MinVersionCode
	if minVer <= 0 {
		minVer = 1
	}
	if minVer > in.VersionCode {
		return Release{}, fmt.Errorf("%w: min_version_code не может превышать version_code", ErrValidation)
	}
	if len(in.FileData) > MaxAPKBytes {
		return Release{}, ErrTooLarge
	}
	dlURL := strings.TrimSpace(in.DownloadURL)
	if len(in.FileData) == 0 && dlURL == "" {
		return Release{}, fmt.Errorf("%w: приложите файл APK или укажите download_url", ErrValidation)
	}

	var sumHex string
	var fileName *string
	var fileData []byte
	var fileSize int
	if len(in.FileData) > 0 {
		sum := sha256.Sum256(in.FileData)
		sumHex = hex.EncodeToString(sum[:])
		fn := strings.TrimSpace(in.FileName)
		if fn == "" {
			fn = fmt.Sprintf("unitrack-%s.apk", vName)
		}
		fileName = &fn
		fileData = in.FileData
		fileSize = len(in.FileData)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Release{}, fmt.Errorf("начало транзакции публикации релиза: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var r Release
	err = tx.QueryRow(ctx, `
		INSERT INTO app_releases (platform, version_code, version_name, min_version_code, download_url, sha256, release_notes, file_name, file_data, file_size_bytes)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		RETURNING id, platform, version_code, version_name, min_version_code, download_url, sha256, release_notes, file_size_bytes, published_at
	`, p, in.VersionCode, vName, minVer, dlURL, sumHex, strings.TrimSpace(in.ReleaseNotes), fileName, fileData, fileSize).Scan(
		&r.ID, &r.Platform, &r.VersionCode, &r.VersionName, &r.MinVersionCode, &r.DownloadURL, &r.SHA256, &r.ReleaseNotes, &r.FileSizeBytes, &r.PublishedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Release{}, ErrConflict
		}
		return Release{}, fmt.Errorf("сохранение релиза: %w", err)
	}

	if r.DownloadURL == "" && len(fileData) > 0 {
		r.DownloadURL = httpserver.BasePath + "/apk/releases/" + r.ID.String() + "/download"
		if _, err := tx.Exec(ctx, `UPDATE app_releases SET download_url = $2 WHERE id = $1`, r.ID, r.DownloadURL); err != nil {
			return Release{}, fmt.Errorf("обновление ссылки скачивания релиза: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return Release{}, fmt.Errorf("фиксация публикации релиза: %w", err)
	}
	return r, nil
}

// Download возвращает бинарный файл APK для скачивания.
func (s *Service) Download(ctx context.Context, id uuid.UUID) (DownloadFile, error) {
	var fn *string
	var vName string
	var data []byte
	err := s.pool.QueryRow(ctx, `
		SELECT file_name, version_name, file_data
		FROM app_releases
		WHERE id = $1 AND is_active = true
	`, id).Scan(&fn, &vName, &data)
	if errors.Is(err, pgx.ErrNoRows) || len(data) == 0 {
		return DownloadFile{}, ErrNotFound
	}
	if err != nil {
		return DownloadFile{}, fmt.Errorf("чтение файла релиза: %w", err)
	}
	name := fmt.Sprintf("unitrack-%s.apk", vName)
	if fn != nil && strings.TrimSpace(*fn) != "" {
		name = *fn
	}
	return DownloadFile{FileName: name, VersionName: vName, Data: data}, nil
}

// EnforceMinVersion отклоняет устаревшие мобильные клиенты (HTTP 426 Upgrade Required), если передан X-App-Version-Code ниже min_version_code.
func EnforceMinVersion(minVerFn func(ctx context.Context, platform string) (int, error)) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			rawVer := strings.TrimSpace(r.Header.Get(AppVersionHeader))
			if rawVer == "" || minVerFn == nil {
				next.ServeHTTP(w, r)
				return
			}
			p := r.URL.Path
			if p == httpserver.BasePath+"/health" ||
				p == httpserver.BasePath+"/ready" ||
				strings.HasPrefix(p, httpserver.BasePath+"/apk/") {
				next.ServeHTTP(w, r)
				return
			}
			clientVer, err := strconv.Atoi(rawVer)
			if err != nil || clientVer <= 0 {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_app_version", "Некорректный заголовок версии приложения", "")
				return
			}
			platform := strings.TrimSpace(r.Header.Get(AppPlatformHeader))
			minVer, err := minVerFn(r.Context(), platform)
			if err == nil && minVer > 0 && clientVer < minVer {
				httpserver.WriteProblem(
					w,
					r,
					http.StatusUpgradeRequired,
					"upgrade_required",
					"Требуется обновление мобильного приложения",
					fmt.Sprintf("Минимальная поддерживаемая версия: %d", minVer),
				)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
