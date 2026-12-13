// Package idempotency реализует промежуточный обработчик идемпотентности мутаций
// по заголовку Idempotency-Key (проектный документ §5, §7).
package idempotency

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
)

const (
	// HeaderName — имя HTTP-заголовка с UUID операции.
	HeaderName = "Idempotency-Key"
	// DefaultTTL — срок хранения ключа и ответа (7 дней, проектный документ §7).
	DefaultTTL = 7 * 24 * time.Hour
	// MaxBodyBytes — максимальный размер тела запроса для кеширования идемпотентности (2 МБ).
	MaxBodyBytes = 2 << 20
)

// ErrNotFound возвращается хранилищем, когда ключ ещё не встречался.
var ErrNotFound = errors.New("ключ идемпотентности не найден")

// Record — сохранённый ответ идемпотентной операции.
type Record struct {
	Key          uuid.UUID
	Method       string
	Path         string
	RequestHash  string
	StatusCode   int
	ResponseBody []byte
	ContentType  string
	ExpiresAt    time.Time
}

// Store — хранилище ключей идемпотентности.
type Store interface {
	Get(ctx context.Context, key uuid.UUID) (Record, error)
	Save(ctx context.Context, rec Record) error
}

// PGStore хранит ключи идемпотентности в таблице idempotency_keys PostgreSQL.
type PGStore struct {
	pool *pgxpool.Pool
}

// NewPGStore создаёт хранилище поверх пула PostgreSQL.
func NewPGStore(pool *pgxpool.Pool) *PGStore {
	return &PGStore{pool: pool}
}

func (s *PGStore) Get(ctx context.Context, key uuid.UUID) (Record, error) {
	const q = `
		SELECT key, method, path, request_hash, status_code, response_body, content_type, expires_at
		FROM idempotency_keys
		WHERE key = $1 AND expires_at > now()
	`
	var rec Record
	err := s.pool.QueryRow(ctx, q, key).Scan(
		&rec.Key,
		&rec.Method,
		&rec.Path,
		&rec.RequestHash,
		&rec.StatusCode,
		&rec.ResponseBody,
		&rec.ContentType,
		&rec.ExpiresAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, ErrNotFound
	}
	if err != nil {
		return Record{}, fmt.Errorf("чтение ключа идемпотентности: %w", err)
	}
	return rec, nil
}

func (s *PGStore) Save(ctx context.Context, rec Record) error {
	const q = `
		INSERT INTO idempotency_keys (key, method, path, request_hash, status_code, response_body, content_type, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (key) DO NOTHING
	`
	if _, err := s.pool.Exec(ctx, q,
		rec.Key,
		rec.Method,
		rec.Path,
		rec.RequestHash,
		rec.StatusCode,
		rec.ResponseBody,
		rec.ContentType,
		rec.ExpiresAt,
	); err != nil {
		return fmt.Errorf("сохранение ключа идемпотентности: %w", err)
	}
	return nil
}

// Middleware кэширует ответы на мутирующие запросы (POST/PATCH/DELETE), если передан Idempotency-Key.
func Middleware(store Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !isMutatingMethod(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			rawKey := r.Header.Get(HeaderName)
			if rawKey == "" {
				next.ServeHTTP(w, r)
				return
			}

			key, err := uuid.Parse(rawKey)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_idempotency_key", "Некорректный Idempotency-Key", "Ожидается UUID")
				return
			}

			bodyBytes, err := io.ReadAll(io.LimitReader(r.Body, MaxBodyBytes+1))
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Не удалось прочитать тело запроса", "")
				return
			}
			if len(bodyBytes) > MaxBodyBytes {
				httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "request_too_large", "Размер тела запроса превышает 2 МБ", "")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(bodyBytes))
			subject := ""
			if claims, ok := platformauth.ClaimsFromContext(r.Context()); ok {
				subject = claims.Subject
			}
			reqHash := hashRequest(subject, r.Method, r.URL.Path, bodyBytes)

			existing, err := store.Get(r.Context(), key)
			if err == nil {
				if existing.RequestHash != reqHash {
					httpserver.WriteProblem(w, r, http.StatusConflict, "idempotency_conflict", "Конфликт Idempotency-Key", "Ключ уже использован с другими параметрами запроса")
					return
				}
				if existing.ContentType != "" {
					w.Header().Set("Content-Type", existing.ContentType)
				}
				w.WriteHeader(existing.StatusCode)
				_, _ = w.Write(existing.ResponseBody) // ошибка записи в сокет не обрабатывается повторно
				return
			}
			if !errors.Is(err, ErrNotFound) {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки идемпотентности", "")
				return
			}

			rec := &responseCapture{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(rec, r)

			// Сохраняем успешные и детерминированные клиентские ответы; 5xx не кэшируем.
			if rec.status < http.StatusInternalServerError {
				_ = store.Save(r.Context(), Record{
					Key:          key,
					Method:       r.Method,
					Path:         r.URL.Path,
					RequestHash:  reqHash,
					StatusCode:   rec.status,
					ResponseBody: rec.body.Bytes(),
					ContentType:  rec.Header().Get("Content-Type"),
					ExpiresAt:    time.Now().UTC().Add(DefaultTTL),
				}) // сбой сохранения ключа не отменяет уже отправленный ответ
			}
		})
	}
}

func isMutatingMethod(method string) bool {
	return method == http.MethodPost || method == http.MethodPatch || method == http.MethodDelete
}

func hashRequest(subject, method, path string, body []byte) string {
	h := sha256.New()
	_, _ = h.Write([]byte(subject)) // hash.Hash.Write не возвращает ошибок
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(method))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write([]byte(path))
	_, _ = h.Write([]byte("|"))
	_, _ = h.Write(body)
	return hex.EncodeToString(h.Sum(nil))
}

type responseCapture struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (c *responseCapture) WriteHeader(code int) {
	c.status = code
	c.ResponseWriter.WriteHeader(code)
}

func (c *responseCapture) Write(b []byte) (int, error) {
	c.body.Write(b)
	return c.ResponseWriter.Write(b)
}
