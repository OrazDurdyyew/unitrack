// Package users реализует управление учётными записями сотрудников института.
package users

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

var (
	// ErrNotFound — пользователь не найден.
	ErrNotFound = errors.New("пользователь не найден")
	// ErrUsernameTaken — логин уже используется.
	ErrUsernameTaken = errors.New("логин уже занят")
	// ErrValidation — ошибка бизнес-валидации.
	ErrValidation = errors.New("ошибка валидации пользователя")
)

// User — доменная модель учётной записи.
type User struct {
	ID                 uuid.UUID
	Username           string
	FullName           string
	Role               platformauth.Role
	FacultyID          *uuid.UUID
	IsActive           bool
	MustChangePassword bool
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

// CreateInput — входные данные создания пользователя.
type CreateInput struct {
	Username           string
	FullName           string
	Role               platformauth.Role
	FacultyID          *uuid.UUID
	Password           string
	MustChangePassword bool
}

// UpdateInput — входные данные изменения пользователя.
type UpdateInput struct {
	FullName  *string
	Role      *platformauth.Role
	FacultyID **uuid.UUID
	IsActive  *bool
}

// Repo работает с таблицей users.
type Repo struct {
	pool *pgxpool.Pool
}

// NewRepo создаёт репозиторий пользователей.
func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool}
}

func (r *Repo) List(ctx context.Context, limit int) ([]User, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		FROM users
		ORDER BY created_at DESC, id DESC
		LIMIT $1
	`
	rows, err := r.pool.Query(ctx, q, limit)
	if err != nil {
		return nil, fmt.Errorf("список пользователей: %w", err)
	}
	defer rows.Close()

	var items []User
	for rows.Next() {
		var u User
		var role string
		if err := rows.Scan(
			&u.ID, &u.Username, &u.FullName, &role, &u.FacultyID,
			&u.IsActive, &u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("чтение строки пользователя: %w", err)
		}
		u.Role = platformauth.Role(role)
		items = append(items, u)
	}
	return items, rows.Err()
}

func (r *Repo) Get(ctx context.Context, id uuid.UUID) (User, error) {
	const q = `
		SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		FROM users
		WHERE id = $1
	`
	var u User
	var role string
	err := r.pool.QueryRow(ctx, q, id).Scan(
		&u.ID, &u.Username, &u.FullName, &role, &u.FacultyID,
		&u.IsActive, &u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("получение пользователя: %w", err)
	}
	u.Role = platformauth.Role(role)
	return u, nil
}

func (r *Repo) Create(ctx context.Context, in CreateInput, passwordHash string) (User, error) {
	const q = `
		INSERT INTO users (username, password_hash, full_name, role, faculty_id, must_change_password)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
	`
	var u User
	var role string
	err := r.pool.QueryRow(ctx, q,
		in.Username, passwordHash, in.FullName, string(in.Role), in.FacultyID, in.MustChangePassword,
	).Scan(
		&u.ID, &u.Username, &u.FullName, &role, &u.FacultyID,
		&u.IsActive, &u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return User{}, ErrUsernameTaken
		}
		return User{}, fmt.Errorf("создание пользователя: %w", err)
	}
	u.Role = platformauth.Role(role)
	return u, nil
}

func (r *Repo) Update(ctx context.Context, id uuid.UUID, fullName string, role platformauth.Role, facultyID *uuid.UUID, isActive bool) (User, error) {
	const q = `
		UPDATE users
		SET full_name = $2, role = $3, faculty_id = $4, is_active = $5, updated_at = now()
		WHERE id = $1
		RETURNING id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
	`
	var u User
	var roleStr string
	err := r.pool.QueryRow(ctx, q, id, fullName, string(role), facultyID, isActive).Scan(
		&u.ID, &u.Username, &u.FullName, &roleStr, &u.FacultyID,
		&u.IsActive, &u.MustChangePassword, &u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, fmt.Errorf("обновление пользователя: %w", err)
	}
	u.Role = platformauth.Role(roleStr)
	return u, nil
}

func (r *Repo) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string, mustChange bool) error {
	const q = `
		UPDATE users
		SET password_hash = $2, must_change_password = $3, updated_at = now()
		WHERE id = $1
	`
	tag, err := r.pool.Exec(ctx, q, id, passwordHash, mustChange)
	if err != nil {
		return fmt.Errorf("смена пароля: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// Service реализует правила управления пользователями.
type Service struct {
	repo *Repo
}

// NewService создаёт сервис пользователей.
func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, limit int) ([]User, error) {
	return s.repo.List(ctx, limit)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (User, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, in CreateInput) (User, error) {
	if len(in.Password) < 10 {
		return User{}, fmt.Errorf("%w: пароль должен быть не короче 10 символов", ErrValidation)
	}
	if err := validateRoleFaculty(in.Role, in.FacultyID); err != nil {
		return User{}, err
	}
	hash, err := platformauth.HashPassword(in.Password)
	if err != nil {
		return User{}, err
	}
	return s.repo.Create(ctx, in, hash)
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (User, error) {
	cur, err := s.repo.Get(ctx, id)
	if err != nil {
		return User{}, err
	}
	if in.FullName != nil {
		cur.FullName = *in.FullName
	}
	if in.Role != nil {
		cur.Role = *in.Role
	}
	if in.FacultyID != nil {
		cur.FacultyID = *in.FacultyID
	}
	if in.IsActive != nil {
		cur.IsActive = *in.IsActive
	}
	if err := validateRoleFaculty(cur.Role, cur.FacultyID); err != nil {
		return User{}, err
	}
	return s.repo.Update(ctx, id, cur.FullName, cur.Role, cur.FacultyID, cur.IsActive)
}

func (s *Service) ChangePassword(ctx context.Context, id uuid.UUID, newPassword string, mustChange bool) error {
	if len(newPassword) < 10 {
		return fmt.Errorf("%w: пароль должен быть не короче 10 символов", ErrValidation)
	}
	hash, err := platformauth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repo.UpdatePassword(ctx, id, hash, mustChange)
}

func validateRoleFaculty(role platformauth.Role, facultyID *uuid.UUID) error {
	switch role {
	case platformauth.RoleSuperAdmin, platformauth.RoleAdmin, platformauth.RoleRector, platformauth.RoleProrector, platformauth.RoleRectorateStaff:
		if facultyID != nil {
			return fmt.Errorf("%w: для ролей руководства и администрации факультет должен быть пустым", ErrValidation)
		}
	case platformauth.RoleDean, platformauth.RoleViceDean, platformauth.RoleTeacher:
		if facultyID == nil {
			return fmt.Errorf("%w: для роли %s обязателен факультет", ErrValidation, role)
		}
	default:
		return fmt.Errorf("%w: неизвестная роль %q", ErrValidation, role)
	}
	return nil
}
