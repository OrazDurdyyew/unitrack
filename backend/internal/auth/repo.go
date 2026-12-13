// Package auth реализует вход, обновление и отзыв токенов, а также профиль /me.
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

var (
	// ErrInvalidCredentials — неверный логин, пароль или учётная запись деактивирована.
	ErrInvalidCredentials = errors.New("неверный логин или пароль")
	// ErrInvalidRefresh — refresh-токен не найден, отозван или истёк.
	ErrInvalidRefresh = errors.New("refresh-токен недействителен")
	// ErrUserNotFound — пользователь не найден.
	ErrUserNotFound = errors.New("пользователь не найден")
)

// UserRecord — запись пользователя для аутентификации и /me.
type UserRecord struct {
	ID                 uuid.UUID
	Username           string
	PasswordHash       string
	FullName           string
	Role               platformauth.Role
	FacultyID          *uuid.UUID
	IsActive           bool
	MustChangePassword bool
}

// RefreshTokenRecord — запись refresh-токена в БД.
type RefreshTokenRecord struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	FamilyID   uuid.UUID
	TokenHash  string
	ExpiresAt  time.Time
	RevokedAt  *time.Time
	ReplacedBy *uuid.UUID
}

// Repo работает с таблицами users и refresh_tokens.
type Repo struct {
	pool *pgxpool.Pool
}

// NewRepo создаёт репозиторий аутентификации.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) FindUserByUsername(ctx context.Context, username string) (UserRecord, error) {
	const q = `
		SELECT id, username, password_hash, full_name, role, faculty_id, is_active, must_change_password
		FROM users
		WHERE username = $1
	`
	var u UserRecord
	var role string
	err := r.pool.QueryRow(ctx, q, username).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.FullName,
		&role, &u.FacultyID, &u.IsActive, &u.MustChangePassword,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRecord{}, ErrUserNotFound
	}
	if err != nil {
		return UserRecord{}, fmt.Errorf("поиск пользователя по логину: %w", err)
	}
	u.Role = platformauth.Role(role)
	return u, nil
}

func (r *Repo) FindUserByID(ctx context.Context, id uuid.UUID) (UserRecord, error) {
	const q = `
		SELECT id, username, password_hash, full_name, role, faculty_id, is_active, must_change_password
		FROM users
		WHERE id = $1
	`
	var u UserRecord
	var role string
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.FullName,
		&role, &u.FacultyID, &u.IsActive, &u.MustChangePassword,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRecord{}, ErrUserNotFound
	}
	if err != nil {
		return UserRecord{}, fmt.Errorf("поиск пользователя по id: %w", err)
	}
	u.Role = platformauth.Role(role)
	return u, nil
}

func (r *Repo) InsertRefreshToken(ctx context.Context, rec RefreshTokenRecord) error {
	const q = `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := r.pool.Exec(ctx, q, rec.ID, rec.UserID, rec.FamilyID, rec.TokenHash, rec.ExpiresAt); err != nil {
		return fmt.Errorf("сохранение refresh-токена: %w", err)
	}
	return nil
}

func (r *Repo) FindRefreshByHash(ctx context.Context, tokenHash string) (RefreshTokenRecord, error) {
	const q = `
		SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by
		FROM refresh_tokens
		WHERE token_hash = $1
	`
	var rec RefreshTokenRecord
	err := r.pool.QueryRow(ctx, q, tokenHash).Scan(
		&rec.ID, &rec.UserID, &rec.FamilyID, &rec.TokenHash,
		&rec.ExpiresAt, &rec.RevokedAt, &rec.ReplacedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return RefreshTokenRecord{}, ErrInvalidRefresh
	}
	if err != nil {
		return RefreshTokenRecord{}, fmt.Errorf("поиск refresh-токена: %w", err)
	}
	return rec, nil
}

// RotateRefreshByHash атомарно под блокировкой FOR UPDATE проверяет и ротирует refresh-токен.
// При повторном использовании уже отозванного или заменённого токена отзывает всё семейство.
func (r *Repo) RotateRefreshByHash(
	ctx context.Context,
	oldHash string,
	nextID uuid.UUID,
	nextHash string,
	nextExpiresAt time.Time,
) (UserRecord, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return UserRecord{}, fmt.Errorf("начало транзакции ротации токена: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var rec RefreshTokenRecord
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, family_id, token_hash, expires_at, revoked_at, replaced_by
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`, oldHash).Scan(
		&rec.ID, &rec.UserID, &rec.FamilyID, &rec.TokenHash,
		&rec.ExpiresAt, &rec.RevokedAt, &rec.ReplacedBy,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserRecord{}, ErrInvalidRefresh
	}
	if err != nil {
		return UserRecord{}, fmt.Errorf("блокировка refresh-токена: %w", err)
	}

	if rec.RevokedAt != nil || rec.ReplacedBy != nil {
		if _, revErr := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE family_id = $1 AND revoked_at IS NULL`, rec.FamilyID); revErr != nil {
			return UserRecord{}, fmt.Errorf("отзыв семейства refresh-токенов: %w", revErr)
		}
		if comErr := tx.Commit(ctx); comErr != nil {
			return UserRecord{}, fmt.Errorf("фиксация отзыва семейства: %w", comErr)
		}
		return UserRecord{}, ErrInvalidRefresh
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		return UserRecord{}, ErrInvalidRefresh
	}

	var u UserRecord
	var role string
	err = tx.QueryRow(ctx, `
		SELECT id, username, password_hash, full_name, role, faculty_id, is_active, must_change_password
		FROM users
		WHERE id = $1
	`, rec.UserID).Scan(
		&u.ID, &u.Username, &u.PasswordHash, &u.FullName,
		&role, &u.FacultyID, &u.IsActive, &u.MustChangePassword,
	)
	if errors.Is(err, pgx.ErrNoRows) || !u.IsActive {
		return UserRecord{}, ErrInvalidRefresh
	}
	if err != nil {
		return UserRecord{}, fmt.Errorf("чтение пользователя при ротации: %w", err)
	}
	u.Role = platformauth.Role(role)

	const insertQ = `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := tx.Exec(ctx, insertQ, nextID, u.ID, rec.FamilyID, nextHash, nextExpiresAt); err != nil {
		return UserRecord{}, fmt.Errorf("вставка нового refresh-токена: %w", err)
	}

	const revokeQ = `
		UPDATE refresh_tokens
		SET revoked_at = now(), replaced_by = $2
		WHERE id = $1 AND revoked_at IS NULL
	`
	tag, err := tx.Exec(ctx, revokeQ, rec.ID, nextID)
	if err != nil {
		return UserRecord{}, fmt.Errorf("отзыв старого refresh-токена: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return UserRecord{}, ErrInvalidRefresh
	}

	if err := tx.Commit(ctx); err != nil {
		return UserRecord{}, fmt.Errorf("фиксация ротации refresh-токена: %w", err)
	}
	return u, nil
}

// RotateRefreshToken атомарно отзывает старый токен и записывает новый в том же семействе.
func (r *Repo) RotateRefreshToken(ctx context.Context, oldID uuid.UUID, next RefreshTokenRecord) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции ротации токена: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const insertQ = `
		INSERT INTO refresh_tokens (id, user_id, family_id, token_hash, expires_at)
		VALUES ($1, $2, $3, $4, $5)
	`
	if _, err := tx.Exec(ctx, insertQ, next.ID, next.UserID, next.FamilyID, next.TokenHash, next.ExpiresAt); err != nil {
		return fmt.Errorf("вставка нового refresh-токена: %w", err)
	}

	const revokeQ = `
		UPDATE refresh_tokens
		SET revoked_at = now(), replaced_by = $2
		WHERE id = $1 AND revoked_at IS NULL
	`
	tag, err := tx.Exec(ctx, revokeQ, oldID, next.ID)
	if err != nil {
		return fmt.Errorf("отзыв старого refresh-токена: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return ErrInvalidRefresh
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация ротации refresh-токена: %w", err)
	}
	return nil
}

// RevokeFamily отзывает все токены семейства (обнаружение повторного использования, §8).
func (r *Repo) RevokeFamily(ctx context.Context, familyID uuid.UUID) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE family_id = $1 AND revoked_at IS NULL
	`
	if _, err := r.pool.Exec(ctx, q, familyID); err != nil {
		return fmt.Errorf("отзыв семейства refresh-токенов: %w", err)
	}
	return nil
}

// RevokeFamilyByHash отзывает всё семейство, которому принадлежит токен (при выходе пользователя).
func (r *Repo) RevokeFamilyByHash(ctx context.Context, tokenHash string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE family_id = (SELECT family_id FROM refresh_tokens WHERE token_hash = $1 LIMIT 1)
		  AND revoked_at IS NULL
	`
	if _, err := r.pool.Exec(ctx, q, tokenHash); err != nil {
		return fmt.Errorf("отзыв семейства refresh-токенов при выходе: %w", err)
	}
	return nil
}

// RevokeByHash отзывает один refresh-токен при выходе пользователя.
func (r *Repo) RevokeByHash(ctx context.Context, tokenHash string) error {
	const q = `
		UPDATE refresh_tokens
		SET revoked_at = now()
		WHERE token_hash = $1 AND revoked_at IS NULL
	`
	if _, err := r.pool.Exec(ctx, q, tokenHash); err != nil {
		return fmt.Errorf("отзыв refresh-токена: %w", err)
	}
	return nil
}
