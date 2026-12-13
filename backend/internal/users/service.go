// Package users реализует управление учётными записями сотрудников института.
package users

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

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
	// ErrInvalidCurrentPassword — неверный текущий пароль при самостоятельной смене.
	ErrInvalidCurrentPassword = errors.New("неверный текущий пароль")
	// ErrLastActiveAdmin — попытка деактивировать или разжаловать последнего активного администратора.
	ErrLastActiveAdmin = errors.New("нельзя убрать последнего активного администратора")
)

const (
	minPasswordRunes = 10
	maxPasswordRunes = 128
)

func validatePassword(password string) error {
	n := utf8.RuneCountInString(password)
	if n < minPasswordRunes || n > maxPasswordRunes {
		return fmt.Errorf("%w: пароль должен содержать от %d до %d символов", ErrValidation, minPasswordRunes, maxPasswordRunes)
	}
	return nil
}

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

// ListFilter задаёт фильтры и пагинацию для списка пользователей.
type ListFilter struct {
	Role      *platformauth.Role
	FacultyID *uuid.UUID
	IsActive  *bool
	Query     string
	Limit     int
	Offset    int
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
	items, _, err := r.ListFiltered(ctx, ListFilter{Limit: limit})
	return items, err
}

// ListFiltered возвращает страницу пользователей по фильтрам с поддержкой курсорного смещения.
func (r *Repo) ListFiltered(ctx context.Context, f ListFilter) ([]User, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	var roleFilter *string
	if f.Role != nil {
		v := string(*f.Role)
		roleFilter = &v
	}
	const q = `
		SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		FROM users
		WHERE ($1::text IS NULL OR role = $1)
		  AND ($2::uuid IS NULL OR faculty_id = $2)
		  AND ($3::boolean IS NULL OR is_active = $3)
		  AND ($4::text = '' OR strpos(lower(full_name), lower($4)) > 0 OR strpos(lower(username), lower($4)) > 0)
		ORDER BY created_at DESC, id DESC
		LIMIT $5 OFFSET $6
	`
	rows, err := r.pool.Query(ctx, q, roleFilter, f.FacultyID, f.IsActive, f.Query, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("список пользователей: %w", err)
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
			return nil, false, fmt.Errorf("чтение строки пользователя: %w", err)
		}
		u.Role = platformauth.Role(role)
		items = append(items, u)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	return items, hasMore, nil
}

// ListAll возвращает всех пользователей без ограничения страницы (для серверного импорта).
func (r *Repo) ListAll(ctx context.Context) ([]User, error) {
	const q = `
		SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		FROM users
		ORDER BY created_at DESC, id DESC
	`
	rows, err := r.pool.Query(ctx, q)
	if err != nil {
		return nil, fmt.Errorf("полный список пользователей: %w", err)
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

func (r *Repo) CountActiveAdmins(ctx context.Context) (int, error) {
	var count int
	err := r.pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND is_active = true`).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("подсчёт активных администраторов: %w", err)
	}
	return count, nil
}

func (r *Repo) UpdatePassword(ctx context.Context, id uuid.UUID, passwordHash string, mustChange bool) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции смены пароля: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	const q = `
		UPDATE users
		SET password_hash = $2, must_change_password = $3, updated_at = now()
		WHERE id = $1
	`
	tag, err := tx.Exec(ctx, q, id, passwordHash, mustChange)
	if err != nil {
		return fmt.Errorf("смена пароля: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, id); err != nil {
		return fmt.Errorf("отзыв refresh-токенов после смены пароля: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация смены пароля: %w", err)
	}
	return nil
}

func (r *Repo) GetPasswordHash(ctx context.Context, id uuid.UUID) (string, error) {
	var hash string
	err := r.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, id).Scan(&hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("чтение хэша пароля: %w", err)
	}
	return hash, nil
}

func (r *Repo) RevokeRefreshTokens(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.pool.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return fmt.Errorf("отзыв refresh-токенов пользователя: %w", err)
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

// ListFiltered возвращает страницу пользователей по фильтрам.
func (s *Service) ListFiltered(ctx context.Context, f ListFilter) ([]User, bool, error) {
	return s.repo.ListFiltered(ctx, f)
}

// ListAll возвращает всех пользователей для серверной привязки при импорте.
func (s *Service) ListAll(ctx context.Context) ([]User, error) {
	return s.repo.ListAll(ctx)
}

func (s *Service) Get(ctx context.Context, id uuid.UUID) (User, error) {
	return s.repo.Get(ctx, id)
}

func (s *Service) Create(ctx context.Context, in CreateInput) (User, error) {
	if err := validatePassword(in.Password); err != nil {
		return User{}, err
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
	wasActiveAdmin := cur.Role == platformauth.RoleAdmin && cur.IsActive
	origRole := cur.Role
	origActive := cur.IsActive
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
	isStillActiveAdmin := cur.Role == platformauth.RoleAdmin && cur.IsActive
	if wasActiveAdmin && !isStillActiveAdmin {
		count, err := s.repo.CountActiveAdmins(ctx)
		if err != nil {
			return User{}, err
		}
		if count <= 1 {
			return User{}, ErrLastActiveAdmin
		}
	}
	updated, err := s.repo.Update(ctx, id, cur.FullName, cur.Role, cur.FacultyID, cur.IsActive)
	if err != nil {
		return User{}, err
	}
	if (origActive && !updated.IsActive) || updated.Role != origRole {
		if revErr := s.repo.RevokeRefreshTokens(ctx, id); revErr != nil {
			return User{}, revErr
		}
	}
	return updated, nil
}

func (s *Service) ChangePassword(ctx context.Context, id uuid.UUID, newPassword string, mustChange bool) error {
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	hash, err := platformauth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repo.UpdatePassword(ctx, id, hash, mustChange)
}

// ChangeSelfPassword проверяет текущий пароль пользователя, задаёт новый и отзывает его refresh-токены.
func (s *Service) ChangeSelfPassword(ctx context.Context, id uuid.UUID, currentPassword, newPassword string) error {
	if currentPassword == "" {
		return ErrInvalidCurrentPassword
	}
	storedHash, err := s.repo.GetPasswordHash(ctx, id)
	if err != nil {
		return err
	}
	ok, err := platformauth.VerifyPassword(currentPassword, storedHash)
	if err != nil || !ok {
		return ErrInvalidCurrentPassword
	}
	if err := validatePassword(newPassword); err != nil {
		return err
	}
	newHash, err := platformauth.HashPassword(newPassword)
	if err != nil {
		return err
	}
	return s.repo.UpdatePassword(ctx, id, newHash, false)
}

// HandoverInput — входные данные передачи дел при замене сотрудника.
type HandoverInput struct {
	FromUserID         uuid.UUID
	ToUserID           *uuid.UUID
	NewUsername        string
	NewFullName        string
	NewPassword        string
	MustChangePassword bool
}

// HandoverResult — итог передачи дел от ушедшего сотрудника новому.
type HandoverResult struct {
	DeactivatedUser   User
	NewUser           User
	GroupsTransferred int64
	DraftsTransferred int64
}

// Handover транзакционно деактивирует ушедшего сотрудника, создаёт (или использует)
// нового сотрудника с той же ролью и факультетом и переводит на него кураторство групп и черновики.
func (s *Service) Handover(ctx context.Context, in HandoverInput) (HandoverResult, error) {
	tx, err := s.repo.pool.Begin(ctx)
	if err != nil {
		return HandoverResult{}, fmt.Errorf("начало транзакции передачи дел: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var from User
	var fromRole string
	err = tx.QueryRow(ctx, `
		SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		FROM users WHERE id = $1 FOR UPDATE
	`, in.FromUserID).Scan(
		&from.ID, &from.Username, &from.FullName, &fromRole, &from.FacultyID,
		&from.IsActive, &from.MustChangePassword, &from.CreatedAt, &from.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return HandoverResult{}, ErrNotFound
	}
	if err != nil {
		return HandoverResult{}, fmt.Errorf("чтение уходящего сотрудника: %w", err)
	}
	from.Role = platformauth.Role(fromRole)

	var target User
	if in.ToUserID != nil {
		if *in.ToUserID == in.FromUserID {
			return HandoverResult{}, fmt.Errorf("%w: нельзя передать дела самому себе", ErrValidation)
		}
		var targetRole string
		err = tx.QueryRow(ctx, `
			SELECT id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
			FROM users WHERE id = $1 FOR UPDATE
		`, *in.ToUserID).Scan(
			&target.ID, &target.Username, &target.FullName, &targetRole, &target.FacultyID,
			&target.IsActive, &target.MustChangePassword, &target.CreatedAt, &target.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return HandoverResult{}, ErrNotFound
		}
		if err != nil {
			return HandoverResult{}, fmt.Errorf("чтение принимающего сотрудника: %w", err)
		}
		target.Role = platformauth.Role(targetRole)
		if !target.IsActive {
			return HandoverResult{}, fmt.Errorf("%w: принимающий сотрудник неактивен", ErrValidation)
		}
	} else {
		if len(in.NewUsername) < 3 || len(in.NewFullName) < 2 {
			return HandoverResult{}, fmt.Errorf("%w: логин и ФИО нового сотрудника обязательны", ErrValidation)
		}
		if err := validatePassword(in.NewPassword); err != nil {
			return HandoverResult{}, err
		}
		hash, err := platformauth.HashPassword(in.NewPassword)
		if err != nil {
			return HandoverResult{}, err
		}
		var targetRole string
		err = tx.QueryRow(ctx, `
			INSERT INTO users (username, password_hash, full_name, role, faculty_id, must_change_password)
			VALUES ($1, $2, $3, $4, $5, $6)
			RETURNING id, username, full_name, role, faculty_id, is_active, must_change_password, created_at, updated_at
		`, in.NewUsername, hash, in.NewFullName, string(from.Role), from.FacultyID, in.MustChangePassword).Scan(
			&target.ID, &target.Username, &target.FullName, &targetRole, &target.FacultyID,
			&target.IsActive, &target.MustChangePassword, &target.CreatedAt, &target.UpdatedAt,
		)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return HandoverResult{}, ErrUsernameTaken
			}
			return HandoverResult{}, fmt.Errorf("создание нового сотрудника: %w", err)
		}
		target.Role = platformauth.Role(targetRole)
	}

	// Защита от потери последнего активного администратора.
	if from.Role == platformauth.RoleAdmin && from.IsActive && target.Role != platformauth.RoleAdmin {
		var adminCount int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM users WHERE role = 'admin' AND is_active = true`).Scan(&adminCount); err != nil {
			return HandoverResult{}, fmt.Errorf("подсчёт администраторов: %w", err)
		}
		if adminCount <= 1 {
			return HandoverResult{}, ErrLastActiveAdmin
		}
	}

	gTag, err := tx.Exec(ctx, `UPDATE study_groups SET curator_id = $2, updated_at = now() WHERE curator_id = $1`, from.ID, target.ID)
	if err != nil {
		return HandoverResult{}, fmt.Errorf("перевод кураторства групп: %w", err)
	}
	rTag, err := tx.Exec(ctx, `UPDATE reports SET author_id = $2, updated_at = now() WHERE author_id = $1 AND status IN ('draft', 'returned')`, from.ID, target.ID)
	if err != nil {
		return HandoverResult{}, fmt.Errorf("перевод черновиков отчётов: %w", err)
	}

	_, err = tx.Exec(ctx, `UPDATE users SET is_active = false, updated_at = now() WHERE id = $1`, from.ID)
	if err != nil {
		return HandoverResult{}, fmt.Errorf("деактивация уходящего сотрудника: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = now() WHERE user_id = $1 AND revoked_at IS NULL`, from.ID); err != nil {
		return HandoverResult{}, fmt.Errorf("отзыв refresh-токенов уходящего сотрудника: %w", err)
	}
	from.IsActive = false

	if err := tx.Commit(ctx); err != nil {
		return HandoverResult{}, fmt.Errorf("фиксация передачи дел: %w", err)
	}

	return HandoverResult{
		DeactivatedUser:   from,
		NewUser:           target,
		GroupsTransferred: gTag.RowsAffected(),
		DraftsTransferred: rTag.RowsAffected(),
	}, nil
}

func validateRoleFaculty(role platformauth.Role, facultyID *uuid.UUID) error {
	switch role {
	case platformauth.RoleAdmin, platformauth.RoleRector, platformauth.RoleProrector, platformauth.RoleRectorateStaff:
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
