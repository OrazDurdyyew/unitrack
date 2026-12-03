// Package structure реализует управление факультетами, общежитиями, учебными годами и группами.
package structure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("запись структуры не найдена")
	ErrConflict = errors.New("конфликт уникальности записи структуры")
)

type Faculty struct {
	ID       uuid.UUID
	Code     string
	Name     string
	IsActive bool
}

type Dormitory struct {
	ID       uuid.UUID
	Name     string
	IsActive bool
}

type AcademicYear struct {
	ID        uuid.UUID
	Name      string
	StartYear int
	StartsAt  time.Time
	EndsAt    time.Time
	IsCurrent bool
}

type StudyGroup struct {
	ID            uuid.UUID
	FacultyID     uuid.UUID
	Name          string
	AdmissionYear int
	Course        int
	Shift         string
	CuratorID     *uuid.UUID
	Status        string
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) ListFaculties(ctx context.Context) ([]Faculty, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, code, name, is_active FROM faculties ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("список факультетов: %w", err)
	}
	defer rows.Close()

	var items []Faculty
	for rows.Next() {
		var f Faculty
		if err := rows.Scan(&f.ID, &f.Code, &f.Name, &f.IsActive); err != nil {
			return nil, fmt.Errorf("чтение факультета: %w", err)
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (s *Service) CreateFaculty(ctx context.Context, code, name string) (Faculty, error) {
	var f Faculty
	err := s.pool.QueryRow(ctx,
		`INSERT INTO faculties (code, name) VALUES ($1, $2) RETURNING id, code, name, is_active`,
		code, name,
	).Scan(&f.ID, &f.Code, &f.Name, &f.IsActive)
	if err != nil {
		return Faculty{}, mapPGError("создание факультета", err)
	}
	return f, nil
}

func (s *Service) UpdateFaculty(ctx context.Context, id uuid.UUID, code, name *string, isActive *bool) (Faculty, error) {
	var f Faculty
	err := s.pool.QueryRow(ctx, `
		UPDATE faculties
		SET code = COALESCE($2, code),
		    name = COALESCE($3, name),
		    is_active = COALESCE($4, is_active),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, code, name, is_active
	`, id, code, name, isActive).Scan(&f.ID, &f.Code, &f.Name, &f.IsActive)
	if err != nil {
		return Faculty{}, mapPGError("обновление факультета", err)
	}
	return f, nil
}

func (s *Service) ListDormitories(ctx context.Context) ([]Dormitory, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, name, is_active FROM dormitories ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("список общежитий: %w", err)
	}
	defer rows.Close()

	var items []Dormitory
	for rows.Next() {
		var d Dormitory
		if err := rows.Scan(&d.ID, &d.Name, &d.IsActive); err != nil {
			return nil, fmt.Errorf("чтение общежития: %w", err)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (s *Service) CreateDormitory(ctx context.Context, name string) (Dormitory, error) {
	var d Dormitory
	err := s.pool.QueryRow(ctx,
		`INSERT INTO dormitories (name) VALUES ($1) RETURNING id, name, is_active`,
		name,
	).Scan(&d.ID, &d.Name, &d.IsActive)
	if err != nil {
		return Dormitory{}, mapPGError("создание общежития", err)
	}
	return d, nil
}

func (s *Service) UpdateDormitory(ctx context.Context, id uuid.UUID, name *string, isActive *bool) (Dormitory, error) {
	var d Dormitory
	err := s.pool.QueryRow(ctx, `
		UPDATE dormitories
		SET name = COALESCE($2, name),
		    is_active = COALESCE($3, is_active),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, name, is_active
	`, id, name, isActive).Scan(&d.ID, &d.Name, &d.IsActive)
	if err != nil {
		return Dormitory{}, mapPGError("обновление общежития", err)
	}
	return d, nil
}

func (s *Service) ListAcademicYears(ctx context.Context) ([]AcademicYear, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, name, start_year, starts_at, ends_at, is_current
		FROM academic_years
		ORDER BY start_year DESC
	`)
	if err != nil {
		return nil, fmt.Errorf("список учебных годов: %w", err)
	}
	defer rows.Close()

	var items []AcademicYear
	for rows.Next() {
		var y AcademicYear
		if err := rows.Scan(&y.ID, &y.Name, &y.StartYear, &y.StartsAt, &y.EndsAt, &y.IsCurrent); err != nil {
			return nil, fmt.Errorf("чтение учебного года: %w", err)
		}
		items = append(items, y)
	}
	return items, rows.Err()
}

func (s *Service) CreateAcademicYear(ctx context.Context, name string, startYear int, startsAt, endsAt time.Time, isCurrent bool) (AcademicYear, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AcademicYear{}, fmt.Errorf("начало транзакции учебного года: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if isCurrent {
		if _, err := tx.Exec(ctx, `UPDATE academic_years SET is_current = false WHERE is_current = true`); err != nil {
			return AcademicYear{}, fmt.Errorf("сброс текущего учебного года: %w", err)
		}
	}

	var y AcademicYear
	err = tx.QueryRow(ctx, `
		INSERT INTO academic_years (name, start_year, starts_at, ends_at, is_current)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, name, start_year, starts_at, ends_at, is_current
	`, name, startYear, startsAt, endsAt, isCurrent).Scan(
		&y.ID, &y.Name, &y.StartYear, &y.StartsAt, &y.EndsAt, &y.IsCurrent,
	)
	if err != nil {
		return AcademicYear{}, mapPGError("создание учебного года", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AcademicYear{}, fmt.Errorf("фиксация учебного года: %w", err)
	}
	return y, nil
}

func (s *Service) UpdateAcademicYear(ctx context.Context, id uuid.UUID, name *string, startsAt, endsAt *time.Time, isCurrent *bool) (AcademicYear, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AcademicYear{}, fmt.Errorf("начало транзакции обновления учебного года: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if isCurrent != nil && *isCurrent {
		if _, err := tx.Exec(ctx, `UPDATE academic_years SET is_current = false WHERE is_current = true AND id <> $1`, id); err != nil {
			return AcademicYear{}, fmt.Errorf("сброс текущего учебного года: %w", err)
		}
	}

	var y AcademicYear
	err = tx.QueryRow(ctx, `
		UPDATE academic_years
		SET name = COALESCE($2, name),
		    starts_at = COALESCE($3, starts_at),
		    ends_at = COALESCE($4, ends_at),
		    is_current = COALESCE($5, is_current),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, name, start_year, starts_at, ends_at, is_current
	`, id, name, startsAt, endsAt, isCurrent).Scan(
		&y.ID, &y.Name, &y.StartYear, &y.StartsAt, &y.EndsAt, &y.IsCurrent,
	)
	if err != nil {
		return AcademicYear{}, mapPGError("обновление учебного года", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AcademicYear{}, fmt.Errorf("фиксация обновления учебного года: %w", err)
	}
	return y, nil
}

func (s *Service) GetStudyGroup(ctx context.Context, id uuid.UUID) (StudyGroup, error) {
	startYear := s.currentStartYear(ctx)
	var g StudyGroup
	err := s.pool.QueryRow(ctx, `
		SELECT id, faculty_id, name, admission_year, shift, curator_id, status
		FROM study_groups WHERE id = $1
	`, id).Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.Shift, &g.CuratorID, &g.Status)
	if err != nil {
		return StudyGroup{}, mapPGError("чтение группы", err)
	}
	g.Course = computeCourse(startYear, g.AdmissionYear)
	return g, nil
}

func (s *Service) currentStartYear(ctx context.Context) int {
	var startYear int
	err := s.pool.QueryRow(ctx, `SELECT start_year FROM academic_years WHERE is_current = true LIMIT 1`).Scan(&startYear)
	if err != nil {
		return time.Now().UTC().Year()
	}
	return startYear
}

func computeCourse(currentStartYear, admissionYear int) int {
	c := currentStartYear - admissionYear + 1
	if c < 1 {
		return 1
	}
	return c
}

// ListAllowedGroupIDs возвращает идентификаторы групп, доступных указанному факультету или куратору (без ограничения в 50 записей).
func (s *Service) ListAllowedGroupIDs(ctx context.Context, facultyID, curatorID *uuid.UUID) ([]uuid.UUID, error) {
	const q = `
		SELECT id
		FROM study_groups
		WHERE ($1::uuid IS NULL OR faculty_id = $1)
		  AND ($2::uuid IS NULL OR curator_id = $2)
		ORDER BY name
	`
	rows, err := s.pool.Query(ctx, q, facultyID, curatorID)
	if err != nil {
		return nil, fmt.Errorf("список доступных групп: %w", err)
	}
	defer rows.Close()

	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("чтение идентификатора группы: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Service) ListStudyGroups(ctx context.Context, facultyID *uuid.UUID, limit int) ([]StudyGroup, error) {
	return s.ListStudyGroupsScoped(ctx, facultyID, nil, limit)
}

func (s *Service) ListStudyGroupsScoped(ctx context.Context, facultyID, curatorID *uuid.UUID, limit int) ([]StudyGroup, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	startYear := s.currentStartYear(ctx)

	const q = `
		SELECT id, faculty_id, name, admission_year, shift, curator_id, status
		FROM study_groups
		WHERE ($1::uuid IS NULL OR faculty_id = $1)
		  AND ($2::uuid IS NULL OR curator_id = $2)
		ORDER BY name
		LIMIT $3
	`
	rows, err := s.pool.Query(ctx, q, facultyID, curatorID, limit)
	if err != nil {
		return nil, fmt.Errorf("список групп: %w", err)
	}
	defer rows.Close()

	var items []StudyGroup
	for rows.Next() {
		var g StudyGroup
		if err := rows.Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.Shift, &g.CuratorID, &g.Status); err != nil {
			return nil, fmt.Errorf("чтение группы: %w", err)
		}
		g.Course = computeCourse(startYear, g.AdmissionYear)
		items = append(items, g)
	}
	return items, rows.Err()
}

func (s *Service) CreateStudyGroup(ctx context.Context, facultyID uuid.UUID, name string, admissionYear int, shift string, curatorID *uuid.UUID) (StudyGroup, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StudyGroup{}, fmt.Errorf("начало транзакции создания группы: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var g StudyGroup
	err = tx.QueryRow(ctx, `
		INSERT INTO study_groups (faculty_id, name, admission_year, shift, curator_id)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, faculty_id, name, admission_year, shift, curator_id, status
	`, facultyID, name, admissionYear, shift, curatorID).Scan(
		&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.Shift, &g.CuratorID, &g.Status,
	)
	if err != nil {
		return StudyGroup{}, mapPGError("создание группы", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO group_name_history (group_id, name, from_date)
		VALUES ($1, $2, CURRENT_DATE)
	`, g.ID, g.Name); err != nil {
		return StudyGroup{}, fmt.Errorf("запись истории названия группы: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return StudyGroup{}, fmt.Errorf("фиксация создания группы: %w", err)
	}

	g.Course = computeCourse(s.currentStartYear(ctx), g.AdmissionYear)
	return g, nil
}

func (s *Service) UpdateStudyGroup(ctx context.Context, id uuid.UUID, name, shift, status *string, curatorID *uuid.UUID, clearCurator bool) (StudyGroup, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StudyGroup{}, fmt.Errorf("начало транзакции обновления группы: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevName string
	if err := tx.QueryRow(ctx, `SELECT name FROM study_groups WHERE id = $1 FOR UPDATE`, id).Scan(&prevName); err != nil {
		return StudyGroup{}, mapPGError("поиск группы", err)
	}

	var g StudyGroup
	err = tx.QueryRow(ctx, `
		UPDATE study_groups
		SET name = COALESCE($2, name),
		    shift = COALESCE($3, shift),
		    status = COALESCE($4, status),
		    curator_id = CASE WHEN $6 THEN NULL ELSE COALESCE($5, curator_id) END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, faculty_id, name, admission_year, shift, curator_id, status
	`, id, name, shift, status, curatorID, clearCurator).Scan(
		&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.Shift, &g.CuratorID, &g.Status,
	)
	if err != nil {
		return StudyGroup{}, mapPGError("обновление группы", err)
	}

	if name != nil && *name != prevName {
		if _, err := tx.Exec(ctx, `UPDATE group_name_history SET to_date = CURRENT_DATE WHERE group_id = $1 AND to_date IS NULL`, id); err != nil {
			return StudyGroup{}, fmt.Errorf("закрытие истории названия группы: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO group_name_history (group_id, name, from_date) VALUES ($1, $2, CURRENT_DATE)`, id, g.Name); err != nil {
			return StudyGroup{}, fmt.Errorf("добавление истории названия группы: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return StudyGroup{}, fmt.Errorf("фиксация обновления группы: %w", err)
	}
	g.Course = computeCourse(s.currentStartYear(ctx), g.AdmissionYear)
	return g, nil
}

func mapPGError(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return fmt.Errorf("%s: %w", op, err)
}
