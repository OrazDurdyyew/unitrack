// Package structure реализует управление факультетами, общежитиями, учебными годами и группами.
package structure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound            = errors.New("запись структуры не найдена")
	ErrConflict            = errors.New("конфликт уникальности записи структуры")
	ErrValidation          = errors.New("ошибка валидации структуры")
	ErrInvalidDates        = errors.New("дата окончания должна быть позже даты начала")
	ErrCannotDeleteCurrent = errors.New("нельзя удалить текущий учебный год")
	ErrDormitoryInUse      = errors.New("в общежитии есть прикреплённые студенты")
)

type Faculty struct {
	ID                   uuid.UUID
	Code                 string
	Name                 string
	IsActive             bool
	DormitoryCheckMode   *string
	DefaultDurationYears *int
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
	ID                     uuid.UUID
	FacultyID              uuid.UUID
	Name                   string
	AdmissionYear          int
	Course                 int
	DurationYears          *int
	EffectiveDurationYears int
	Shift                  string
	CuratorID              *uuid.UUID
	Status                 string
	CustomFields           map[string]any
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func isValidDormMode(mode *string) bool {
	if mode == nil {
		return true
	}
	return *mode == "by_group" || *mode == "by_room"
}

func isValidDurationYears(years *int) bool {
	if years == nil {
		return true
	}
	return *years >= 1 && *years <= 8
}

func (s *Service) ListFaculties(ctx context.Context) ([]Faculty, error) {
	return s.ListFacultiesFiltered(ctx, nil)
}

// ListFacultiesFiltered возвращает факультеты с опциональным фильтром активности.
func (s *Service) ListFacultiesFiltered(ctx context.Context, isActive *bool) ([]Faculty, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, code, name, is_active, dormitory_check_mode, default_duration_years
		FROM faculties
		WHERE ($1::boolean IS NULL OR is_active = $1)
		ORDER BY name
	`, isActive)
	if err != nil {
		return nil, fmt.Errorf("список факультетов: %w", err)
	}
	defer rows.Close()

	var items []Faculty
	for rows.Next() {
		var f Faculty
		if err := rows.Scan(&f.ID, &f.Code, &f.Name, &f.IsActive, &f.DormitoryCheckMode, &f.DefaultDurationYears); err != nil {
			return nil, fmt.Errorf("чтение факультета: %w", err)
		}
		items = append(items, f)
	}
	return items, rows.Err()
}

func (s *Service) CreateFaculty(ctx context.Context, code, name string) (Faculty, error) {
	return s.CreateFacultyWithOptions(ctx, code, name, nil, nil)
}

func (s *Service) CreateFacultyWithMode(ctx context.Context, code, name string, dormCheckMode *string) (Faculty, error) {
	return s.CreateFacultyWithOptions(ctx, code, name, dormCheckMode, nil)
}

// CreateFacultyWithOptions создаёт факультет с необязательными режимом общежития и сроком обучения.
func (s *Service) CreateFacultyWithOptions(ctx context.Context, code, name string, dormCheckMode *string, defaultDurationYears *int) (Faculty, error) {
	if !isValidDormMode(dormCheckMode) || !isValidDurationYears(defaultDurationYears) {
		return Faculty{}, ErrValidation
	}
	var f Faculty
	err := s.pool.QueryRow(ctx,
		`INSERT INTO faculties (code, name, dormitory_check_mode, default_duration_years) VALUES ($1, $2, $3, $4) RETURNING id, code, name, is_active, dormitory_check_mode, default_duration_years`,
		code, name, dormCheckMode, defaultDurationYears,
	).Scan(&f.ID, &f.Code, &f.Name, &f.IsActive, &f.DormitoryCheckMode, &f.DefaultDurationYears)
	if err != nil {
		return Faculty{}, mapPGError("создание факультета", err)
	}
	return f, nil
}

func (s *Service) UpdateFaculty(ctx context.Context, id uuid.UUID, code, name *string, isActive *bool) (Faculty, error) {
	return s.UpdateFacultyWithOptions(ctx, id, code, name, isActive, nil, false, nil, false)
}

func (s *Service) UpdateFacultyWithMode(ctx context.Context, id uuid.UUID, code, name *string, isActive *bool, dormCheckMode *string, clearDormCheckMode bool) (Faculty, error) {
	return s.UpdateFacultyWithOptions(ctx, id, code, name, isActive, dormCheckMode, clearDormCheckMode, nil, false)
}

// UpdateFacultyWithOptions обновляет параметры факультета, включая режим общежития и срок обучения по умолчанию.
func (s *Service) UpdateFacultyWithOptions(ctx context.Context, id uuid.UUID, code, name *string, isActive *bool, dormCheckMode *string, clearDormCheckMode bool, defaultDurationYears *int, clearDefaultDuration bool) (Faculty, error) {
	if (!clearDormCheckMode && !isValidDormMode(dormCheckMode)) || (!clearDefaultDuration && !isValidDurationYears(defaultDurationYears)) {
		return Faculty{}, ErrValidation
	}
	var f Faculty
	err := s.pool.QueryRow(ctx, `
		UPDATE faculties
		SET code = COALESCE($2, code),
		    name = COALESCE($3, name),
		    is_active = COALESCE($4, is_active),
		    dormitory_check_mode = CASE WHEN $6 THEN NULL ELSE COALESCE($5, dormitory_check_mode) END,
		    default_duration_years = CASE WHEN $8 THEN NULL ELSE COALESCE($7, default_duration_years) END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, code, name, is_active, dormitory_check_mode, default_duration_years
	`, id, code, name, isActive, dormCheckMode, clearDormCheckMode, defaultDurationYears, clearDefaultDuration).Scan(&f.ID, &f.Code, &f.Name, &f.IsActive, &f.DormitoryCheckMode, &f.DefaultDurationYears)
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

// DeleteDormitory полностью удаляет общежитие, если к нему не привязаны студенты.
func (s *Service) DeleteDormitory(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции удаления общежития: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dummy uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM dormitories WHERE id = $1 FOR UPDATE`, id).Scan(&dummy); err != nil {
		return mapPGError("поиск общежития", err)
	}

	var inUse bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM students WHERE dormitory_id = $1)`, id).Scan(&inUse); err != nil {
		return fmt.Errorf("проверка студентов общежития: %w", err)
	}
	if inUse {
		return ErrDormitoryInUse
	}

	if _, err := tx.Exec(ctx, `DELETE FROM dormitories WHERE id = $1`, id); err != nil {
		return fmt.Errorf("удаление общежития: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация удаления общежития: %w", err)
	}
	return nil
}

// TransferDormitoryStudents переводит всех жильцов из одного общежития в другое или полностью открепляет их.
func (s *Service) TransferDormitoryStudents(ctx context.Context, fromDormID uuid.UUID, targetDormID *uuid.UUID, clearRoom bool) (int, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("начало транзакции перевода жильцов: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dummy uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT id FROM dormitories WHERE id = $1 FOR UPDATE`, fromDormID).Scan(&dummy); err != nil {
		return 0, mapPGError("поиск исходного общежития", err)
	}

	if targetDormID != nil {
		if *targetDormID == fromDormID {
			return 0, ErrValidation
		}
		if err := tx.QueryRow(ctx, `SELECT id FROM dormitories WHERE id = $1`, *targetDormID).Scan(&dummy); err != nil {
			return 0, mapPGError("поиск целевого общежития", err)
		}
	}

	tag, err := tx.Exec(ctx, `
		UPDATE students
		SET dormitory_id = $2,
		    dormitory_room = CASE WHEN $2::uuid IS NULL OR $3 THEN NULL ELSE dormitory_room END,
		    updated_at = now()
		WHERE dormitory_id = $1
	`, fromDormID, targetDormID, clearRoom)
	if err != nil {
		return 0, fmt.Errorf("перевод жильцов общежития: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("фиксация перевода жильцов: %w", err)
	}
	return int(tag.RowsAffected()), nil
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
	if !endsAt.After(startsAt) {
		return AcademicYear{}, ErrInvalidDates
	}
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

func (s *Service) UpdateAcademicYear(ctx context.Context, id uuid.UUID, name *string, startYear *int, startsAt, endsAt *time.Time, isCurrent *bool) (AcademicYear, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AcademicYear{}, fmt.Errorf("начало транзакции обновления учебного года: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var curStart, curEnd time.Time
	if err := tx.QueryRow(ctx, `SELECT starts_at, ends_at FROM academic_years WHERE id = $1 FOR UPDATE`, id).Scan(&curStart, &curEnd); err != nil {
		return AcademicYear{}, mapPGError("поиск учебного года", err)
	}
	effStart := curStart
	if startsAt != nil {
		effStart = *startsAt
	}
	effEnd := curEnd
	if endsAt != nil {
		effEnd = *endsAt
	}
	if !effEnd.After(effStart) {
		return AcademicYear{}, ErrInvalidDates
	}

	if isCurrent != nil && *isCurrent {
		if _, err := tx.Exec(ctx, `UPDATE academic_years SET is_current = false WHERE is_current = true AND id <> $1`, id); err != nil {
			return AcademicYear{}, fmt.Errorf("сброс текущего учебного года: %w", err)
		}
	}

	var y AcademicYear
	err = tx.QueryRow(ctx, `
		UPDATE academic_years
		SET name = COALESCE($2, name),
		    start_year = COALESCE($3, start_year),
		    starts_at = COALESCE($4, starts_at),
		    ends_at = COALESCE($5, ends_at),
		    is_current = COALESCE($6, is_current),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, name, start_year, starts_at, ends_at, is_current
	`, id, name, startYear, startsAt, endsAt, isCurrent).Scan(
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

// DeleteAcademicYear удаляет учебный год, если он не отмечен как текущий.
func (s *Service) DeleteAcademicYear(ctx context.Context, id uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции удаления учебного года: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var isCurrent bool
	if err := tx.QueryRow(ctx, `SELECT is_current FROM academic_years WHERE id = $1 FOR UPDATE`, id).Scan(&isCurrent); err != nil {
		return mapPGError("поиск учебного года", err)
	}
	if isCurrent {
		return ErrCannotDeleteCurrent
	}
	if _, err := tx.Exec(ctx, `DELETE FROM academic_years WHERE id = $1`, id); err != nil {
		return fmt.Errorf("удаление учебного года: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("фиксация удаления учебного года: %w", err)
	}
	return nil
}

func (s *Service) GetStudyGroup(ctx context.Context, id uuid.UUID) (StudyGroup, error) {
	startYear := s.currentStartYear(ctx)
	var g StudyGroup
	var cfRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT sg.id, sg.faculty_id, sg.name, sg.admission_year, sg.duration_years,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS effective_duration_years,
		       sg.shift, sg.curator_id, sg.status, sg.custom_fields
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE sg.id = $1
	`, id).Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.EffectiveDurationYears, &g.Shift, &g.CuratorID, &g.Status, &cfRaw)
	if err != nil {
		return StudyGroup{}, mapPGError("чтение группы", err)
	}
	g.Course = computeCourse(startYear, g.AdmissionYear)
	g.CustomFields = decodeCustomFields(cfRaw)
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
	items, _, err := s.ListStudyGroupsPaginated(ctx, facultyID, curatorID, limit, 0)
	return items, err
}

// StudyGroupFilter задаёт фильтры и пагинацию списка учебных групп.
type StudyGroupFilter struct {
	FacultyID *uuid.UUID
	CuratorID *uuid.UUID
	Shift     *string
	Status    *string
	Query     string
	Limit     int
	Offset    int
}

// ListStudyGroupsPaginated возвращает страницу групп с поддержкой курсорного смещения.
func (s *Service) ListStudyGroupsPaginated(ctx context.Context, facultyID, curatorID *uuid.UUID, limit, offset int) ([]StudyGroup, bool, error) {
	return s.ListStudyGroupsFiltered(ctx, StudyGroupFilter{
		FacultyID: facultyID,
		CuratorID: curatorID,
		Limit:     limit,
		Offset:    offset,
	})
}

// ListStudyGroupsFiltered возвращает страницу групп с фильтрацией по факультету, куратору, смене, статусу и поиску.
func (s *Service) ListStudyGroupsFiltered(ctx context.Context, f StudyGroupFilter) ([]StudyGroup, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	startYear := s.currentStartYear(ctx)

	const q = `
		SELECT sg.id, sg.faculty_id, sg.name, sg.admission_year, sg.duration_years,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS effective_duration_years,
		       sg.shift, sg.curator_id, sg.status, sg.custom_fields
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE ($1::uuid IS NULL OR sg.faculty_id = $1)
		  AND ($2::uuid IS NULL OR sg.curator_id = $2)
		  AND ($3::text IS NULL OR sg.shift = $3)
		  AND ($4::text IS NULL OR sg.status = $4)
		  AND ($5::text = '' OR strpos(lower(sg.name), lower($5)) > 0)
		ORDER BY sg.name ASC, sg.id ASC
		LIMIT $6 OFFSET $7
	`
	rows, err := s.pool.Query(ctx, q, f.FacultyID, f.CuratorID, f.Shift, f.Status, f.Query, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("список групп: %w", err)
	}
	defer rows.Close()

	var items []StudyGroup
	for rows.Next() {
		var g StudyGroup
		var cfRaw []byte
		if err := rows.Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.EffectiveDurationYears, &g.Shift, &g.CuratorID, &g.Status, &cfRaw); err != nil {
			return nil, false, fmt.Errorf("чтение группы: %w", err)
		}
		g.Course = computeCourse(startYear, g.AdmissionYear)
		g.CustomFields = decodeCustomFields(cfRaw)
		items = append(items, g)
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

// ListAllStudyGroupsScoped возвращает все группы в заданной области доступа без ограничения страницы (для импорта).
func (s *Service) ListAllStudyGroupsScoped(ctx context.Context, facultyID, curatorID *uuid.UUID) ([]StudyGroup, error) {
	startYear := s.currentStartYear(ctx)
	const q = `
		SELECT sg.id, sg.faculty_id, sg.name, sg.admission_year, sg.duration_years,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS effective_duration_years,
		       sg.shift, sg.curator_id, sg.status, sg.custom_fields
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE ($1::uuid IS NULL OR sg.faculty_id = $1)
		  AND ($2::uuid IS NULL OR sg.curator_id = $2)
		ORDER BY sg.name ASC, sg.id ASC
	`
	rows, err := s.pool.Query(ctx, q, facultyID, curatorID)
	if err != nil {
		return nil, fmt.Errorf("полный список групп: %w", err)
	}
	defer rows.Close()

	var items []StudyGroup
	for rows.Next() {
		var g StudyGroup
		var cfRaw []byte
		if err := rows.Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.EffectiveDurationYears, &g.Shift, &g.CuratorID, &g.Status, &cfRaw); err != nil {
			return nil, fmt.Errorf("чтение группы: %w", err)
		}
		g.Course = computeCourse(startYear, g.AdmissionYear)
		g.CustomFields = decodeCustomFields(cfRaw)
		items = append(items, g)
	}
	return items, rows.Err()
}

// CreateStudyGroupOptions — параметры создания учебной группы.
type CreateStudyGroupOptions struct {
	FacultyID     uuid.UUID
	Name          string
	AdmissionYear int
	DurationYears *int
	Shift         string
	CuratorID     *uuid.UUID
	CustomFields  map[string]any
}

func (s *Service) CreateStudyGroup(ctx context.Context, facultyID uuid.UUID, name string, admissionYear int, shift string, curatorID *uuid.UUID) (StudyGroup, error) {
	return s.CreateStudyGroupWithOptions(ctx, CreateStudyGroupOptions{
		FacultyID:     facultyID,
		Name:          name,
		AdmissionYear: admissionYear,
		Shift:         shift,
		CuratorID:     curatorID,
	})
}

func (s *Service) CreateStudyGroupWithCustomFields(ctx context.Context, facultyID uuid.UUID, name string, admissionYear int, shift string, curatorID *uuid.UUID, customFields map[string]any) (StudyGroup, error) {
	return s.CreateStudyGroupWithOptions(ctx, CreateStudyGroupOptions{
		FacultyID:     facultyID,
		Name:          name,
		AdmissionYear: admissionYear,
		Shift:         shift,
		CuratorID:     curatorID,
		CustomFields:  customFields,
	})
}

// CreateStudyGroupWithOptions создаёт учебную группу с необязательным сроком обучения и дополнительными полями.
func (s *Service) CreateStudyGroupWithOptions(ctx context.Context, opts CreateStudyGroupOptions) (StudyGroup, error) {
	if opts.AdmissionYear < 2000 || opts.AdmissionYear > 2100 || !isValidDurationYears(opts.DurationYears) {
		return StudyGroup{}, ErrValidation
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StudyGroup{}, fmt.Errorf("начало транзакции создания группы: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	cfBytes := encodeCustomFields(opts.CustomFields)
	var g StudyGroup
	var cfRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO study_groups (faculty_id, name, admission_year, duration_years, shift, curator_id, custom_fields)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, faculty_id, name, admission_year, duration_years, shift, curator_id, status, custom_fields
	`, opts.FacultyID, opts.Name, opts.AdmissionYear, opts.DurationYears, opts.Shift, opts.CuratorID, cfBytes).Scan(
		&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.Shift, &g.CuratorID, &g.Status, &cfRaw,
	)
	if err != nil {
		return StudyGroup{}, mapPGError("создание группы", err)
	}
	g.CustomFields = decodeCustomFields(cfRaw)

	if err := tx.QueryRow(ctx, `
		SELECT COALESCE($2::int, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int
		FROM faculties f WHERE f.id = $1
	`, g.FacultyID, g.DurationYears).Scan(&g.EffectiveDurationYears); err != nil {
		return StudyGroup{}, fmt.Errorf("вычисление срока обучения группы: %w", err)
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

// UpdateStudyGroupOptions — параметры частичного обновления учебной группы.
type UpdateStudyGroupOptions struct {
	Name               *string
	AdmissionYear      *int
	DurationYears      *int
	ClearDurationYears bool
	Shift              *string
	Status             *string
	CuratorID          *uuid.UUID
	ClearCurator       bool
	CustomFields       map[string]any
	HasCustomFields    bool
}

func (s *Service) UpdateStudyGroup(ctx context.Context, id uuid.UUID, name, shift, status *string, curatorID *uuid.UUID, clearCurator bool) (StudyGroup, error) {
	return s.UpdateStudyGroupWithOptions(ctx, id, UpdateStudyGroupOptions{
		Name:         name,
		Shift:        shift,
		Status:       status,
		CuratorID:    curatorID,
		ClearCurator: clearCurator,
	})
}

func (s *Service) UpdateStudyGroupWithCustomFields(ctx context.Context, id uuid.UUID, name, shift, status *string, curatorID *uuid.UUID, clearCurator bool, customFields map[string]any, hasCustomFields bool) (StudyGroup, error) {
	return s.UpdateStudyGroupWithOptions(ctx, id, UpdateStudyGroupOptions{
		Name:            name,
		Shift:           shift,
		Status:          status,
		CuratorID:       curatorID,
		ClearCurator:    clearCurator,
		CustomFields:    customFields,
		HasCustomFields: hasCustomFields,
	})
}

// UpdateStudyGroupWithOptions обновляет группу, включая год поступления (курс), срок обучения и историю переименований.
func (s *Service) UpdateStudyGroupWithOptions(ctx context.Context, id uuid.UUID, opts UpdateStudyGroupOptions) (StudyGroup, error) {
	if opts.AdmissionYear != nil && (*opts.AdmissionYear < 2000 || *opts.AdmissionYear > 2100) {
		return StudyGroup{}, ErrValidation
	}
	if !opts.ClearDurationYears && !isValidDurationYears(opts.DurationYears) {
		return StudyGroup{}, ErrValidation
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return StudyGroup{}, fmt.Errorf("начало транзакции обновления группы: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var prevName string
	if err := tx.QueryRow(ctx, `SELECT name FROM study_groups WHERE id = $1 FOR UPDATE`, id).Scan(&prevName); err != nil {
		return StudyGroup{}, mapPGError("поиск группы", err)
	}

	var cfBytes []byte
	if opts.HasCustomFields {
		cfBytes = encodeCustomFields(opts.CustomFields)
	}

	var g StudyGroup
	var cfRaw []byte
	err = tx.QueryRow(ctx, `
		UPDATE study_groups
		SET name = COALESCE($2, name),
		    shift = COALESCE($3, shift),
		    status = COALESCE($4, status),
		    curator_id = CASE WHEN $6 THEN NULL ELSE COALESCE($5, curator_id) END,
		    custom_fields = CASE WHEN $7 THEN $8 ELSE custom_fields END,
		    admission_year = COALESCE($9, admission_year),
		    duration_years = CASE WHEN $11 THEN NULL ELSE COALESCE($10, duration_years) END,
		    updated_at = now()
		WHERE id = $1
		RETURNING id, faculty_id, name, admission_year, duration_years, shift, curator_id, status, custom_fields
	`, id, opts.Name, opts.Shift, opts.Status, opts.CuratorID, opts.ClearCurator, opts.HasCustomFields, cfBytes, opts.AdmissionYear, opts.DurationYears, opts.ClearDurationYears).Scan(
		&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.Shift, &g.CuratorID, &g.Status, &cfRaw,
	)
	if err != nil {
		return StudyGroup{}, mapPGError("обновление группы", err)
	}
	g.CustomFields = decodeCustomFields(cfRaw)

	if err := tx.QueryRow(ctx, `
		SELECT COALESCE($2::int, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int
		FROM faculties f WHERE f.id = $1
	`, g.FacultyID, g.DurationYears).Scan(&g.EffectiveDurationYears); err != nil {
		return StudyGroup{}, fmt.Errorf("вычисление срока обучения группы: %w", err)
	}

	if opts.Name != nil && *opts.Name != prevName {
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

func encodeCustomFields(cf map[string]any) []byte {
	if len(cf) == 0 {
		return []byte("{}")
	}
	b, err := json.Marshal(cf)
	if err != nil {
		return []byte("{}")
	}
	return b
}

func decodeCustomFields(raw []byte) map[string]any {
	if len(raw) == 0 {
		return map[string]any{}
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return map[string]any{}
	}
	return out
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

// RolloverResult описывает результат массового перевода групп и студентов на новый учебный год.
type RolloverResult struct {
	AcademicYearID    uuid.UUID
	AcademicYearName  string
	GroupsPromoted    int
	GroupsGraduated   int
	StudentsGraduated int
}

// GroupNameHistoryEntry описывает историческое название учебной группы.
type GroupNameHistoryEntry struct {
	ID       uuid.UUID
	GroupID  uuid.UUID
	Name     string
	FromDate time.Time
	ToDate   *time.Time
}

// RolloverPreviewItem описывает предполагаемое действие для конкретной группы при переходе учебного года.
type RolloverPreviewItem struct {
	GroupID       uuid.UUID
	FacultyName   string
	CurrentName   string
	ProposedName  string
	CurrentCourse int
	NextCourse    int
	DurationYears int
	Action        string
	StudentsCount int
	HasConflict   bool
}

// RolloverPreviewResult содержит предпросмотр массового перевода групп.
type RolloverPreviewResult struct {
	AcademicYearID   uuid.UUID
	AcademicYearName string
	MaxCourse        int
	Items            []RolloverPreviewItem
}

var groupCourseDigits = regexp.MustCompile(`(\D|^)([1-9])(\d{2})(\D|$)`)

func bumpGroupNameCourse(name string, nextCourse int) string {
	if nextCourse < 1 || nextCourse > 9 {
		return name
	}
	return groupCourseDigits.ReplaceAllString(name, "${1}"+strconv.Itoa(nextCourse)+"${3}${4}")
}

// ListStudyGroupNameHistory возвращает историю переименований учебной группы от новых к старым.
func (s *Service) ListStudyGroupNameHistory(ctx context.Context, groupID uuid.UUID) ([]GroupNameHistoryEntry, error) {
	var exists bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM study_groups WHERE id = $1)`, groupID).Scan(&exists); err != nil {
		return nil, fmt.Errorf("проверка группы для истории: %w", err)
	}
	if !exists {
		return nil, ErrNotFound
	}

	rows, err := s.pool.Query(ctx, `
		SELECT id, group_id, name, from_date, to_date
		FROM group_name_history
		WHERE group_id = $1
		ORDER BY from_date DESC, created_at DESC
	`, groupID)
	if err != nil {
		return nil, fmt.Errorf("история названий группы: %w", err)
	}
	defer rows.Close()

	out := make([]GroupNameHistoryEntry, 0)
	for rows.Next() {
		var entry GroupNameHistoryEntry
		if err := rows.Scan(&entry.ID, &entry.GroupID, &entry.Name, &entry.FromDate, &entry.ToDate); err != nil {
			return nil, fmt.Errorf("чтение истории названия группы: %w", err)
		}
		out = append(out, entry)
	}
	return out, rows.Err()
}

// PreviewRolloverAcademicYear моделирует переход групп на целевой учебный год без изменения базы данных.
func (s *Service) PreviewRolloverAcademicYear(ctx context.Context, targetYearID uuid.UUID, maxCourse int) (RolloverPreviewResult, error) {
	if maxCourse < 1 || maxCourse > 8 {
		maxCourse = 0
	}
	var year AcademicYear
	err := s.pool.QueryRow(ctx, `
		SELECT id, name, start_year, starts_at, ends_at, is_current
		FROM academic_years WHERE id = $1
	`, targetYearID).Scan(&year.ID, &year.Name, &year.StartYear, &year.StartsAt, &year.EndsAt, &year.IsCurrent)
	if err != nil {
		return RolloverPreviewResult{}, mapPGError("поиск учебного года", err)
	}

	currentStartYear := s.currentStartYear(ctx)

	occupied := make(map[uuid.UUID]map[string]uuid.UUID)
	occRows, err := s.pool.Query(ctx, `SELECT id, faculty_id, name FROM study_groups`)
	if err != nil {
		return RolloverPreviewResult{}, fmt.Errorf("загрузка занятых названий групп: %w", err)
	}
	defer occRows.Close()
	for occRows.Next() {
		var gid, fid uuid.UUID
		var gname string
		if err := occRows.Scan(&gid, &fid, &gname); err != nil {
			return RolloverPreviewResult{}, fmt.Errorf("чтение названия группы: %w", err)
		}
		if occupied[fid] == nil {
			occupied[fid] = make(map[string]uuid.UUID)
		}
		occupied[fid][gname] = gid
	}
	if err := occRows.Err(); err != nil {
		return RolloverPreviewResult{}, err
	}
	occRows.Close()

	rows, err := s.pool.Query(ctx, `
		SELECT sg.id, sg.faculty_id, f.name, sg.name, sg.admission_year,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS duration_years,
		       (SELECT COUNT(*)::int FROM students st WHERE st.group_id = sg.id AND st.status = 'studying' AND st.is_active = true) AS students_count
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE sg.status = 'active'
		ORDER BY sg.admission_year ASC, sg.name ASC
	`)
	if err != nil {
		return RolloverPreviewResult{}, fmt.Errorf("чтение активных групп для предпросмотра: %w", err)
	}
	defer rows.Close()

	res := RolloverPreviewResult{
		AcademicYearID:   year.ID,
		AcademicYearName: year.Name,
		MaxCourse:        maxCourse,
		Items:            []RolloverPreviewItem{},
	}

	for rows.Next() {
		var gid, fid uuid.UUID
		var facName, curName string
		var admYear, durYears, stCount int
		if err := rows.Scan(&gid, &fid, &facName, &curName, &admYear, &durYears, &stCount); err != nil {
			return RolloverPreviewResult{}, fmt.Errorf("чтение строки предпросмотра перевода: %w", err)
		}
		curCourse := computeCourse(currentStartYear, admYear)
		nextCourse := computeCourse(year.StartYear, admYear)
		limitCourse := durYears
		if maxCourse >= 1 && maxCourse <= 8 {
			limitCourse = maxCourse
		}
		proposed := bumpGroupNameCourse(curName, nextCourse)
		item := RolloverPreviewItem{
			GroupID:       gid,
			FacultyName:   facName,
			CurrentName:   curName,
			ProposedName:  proposed,
			CurrentCourse: curCourse,
			NextCourse:    nextCourse,
			DurationYears: durYears,
			StudentsCount: stCount,
		}
		if nextCourse > limitCourse {
			item.Action = "graduate"
			item.ProposedName = curName
		} else {
			item.Action = "promote"
			if proposed != curName {
				if facMap := occupied[fid]; facMap != nil {
					if holder, taken := facMap[proposed]; taken && holder != gid {
						item.HasConflict = true
					} else {
						delete(facMap, curName)
						facMap[proposed] = gid
					}
				}
			}
		}
		res.Items = append(res.Items, item)
	}
	return res, rows.Err()
}

// RolloverOptions — параметры выборочного перевода групп на новый учебный год.
type RolloverOptions struct {
	MaxCourse       int
	Overrides       map[uuid.UUID]string
	ActionOverrides map[uuid.UUID]string
	GroupIDs        []uuid.UUID
	HasGroupFilter  bool
}

// RolloverAcademicYear переключает текущий учебный год, повышает курсы активных групп
// (с обновлением названия и истории переименований) и выпускает старшие курсы со студентами.
func (s *Service) RolloverAcademicYear(ctx context.Context, targetYearID uuid.UUID, maxCourse int) (RolloverResult, error) {
	return s.RolloverAcademicYearWithOptions(ctx, targetYearID, RolloverOptions{MaxCourse: maxCourse})
}

// RolloverAcademicYearWithOverrides выполняет перевод групп на новый учебный год с учётом ручных переименований.
func (s *Service) RolloverAcademicYearWithOverrides(
	ctx context.Context,
	targetYearID uuid.UUID,
	maxCourse int,
	overrides map[uuid.UUID]string,
) (RolloverResult, error) {
	return s.RolloverAcademicYearWithOptions(ctx, targetYearID, RolloverOptions{
		MaxCourse: maxCourse,
		Overrides: overrides,
	})
}

// RolloverAcademicYearWithOptions выполняет перевод выбранных или всех активных групп на целевой учебный год.
func (s *Service) RolloverAcademicYearWithOptions(
	ctx context.Context,
	targetYearID uuid.UUID,
	opts RolloverOptions,
) (RolloverResult, error) {
	maxCourse := opts.MaxCourse
	if maxCourse < 1 || maxCourse > 8 {
		maxCourse = 0
	}
	overrides := opts.Overrides
	actionOverrides := opts.ActionOverrides
	var allowedGroups map[uuid.UUID]struct{}
	if opts.HasGroupFilter {
		allowedGroups = make(map[uuid.UUID]struct{}, len(opts.GroupIDs))
		for _, gid := range opts.GroupIDs {
			allowedGroups[gid] = struct{}{}
		}
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RolloverResult{}, fmt.Errorf("начало транзакции перехода на учебный год: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var year AcademicYear
	err = tx.QueryRow(ctx, `
		SELECT id, name, start_year, starts_at, ends_at, is_current
		FROM academic_years WHERE id = $1 FOR UPDATE
	`, targetYearID).Scan(&year.ID, &year.Name, &year.StartYear, &year.StartsAt, &year.EndsAt, &year.IsCurrent)
	if err != nil {
		return RolloverResult{}, mapPGError("поиск учебного года", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE academic_years SET is_current = false, updated_at = now() WHERE is_current = true`); err != nil {
		return RolloverResult{}, fmt.Errorf("сброс текущего учебного года: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE academic_years SET is_current = true, updated_at = now() WHERE id = $1`, targetYearID); err != nil {
		return RolloverResult{}, fmt.Errorf("установка текущего учебного года: %w", err)
	}

	rows, err := tx.Query(ctx, `
		SELECT sg.id, sg.faculty_id, sg.name, sg.admission_year,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS duration_years
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE sg.status = 'active'
		ORDER BY sg.admission_year ASC, sg.name ASC
	`)
	if err != nil {
		return RolloverResult{}, fmt.Errorf("чтение активных групп для перевода: %w", err)
	}
	defer rows.Close()

	type grpRow struct {
		ID            uuid.UUID
		FacultyID     uuid.UUID
		Name          string
		AdmissionYear int
		DurationYears int
	}
	var groups []grpRow
	for rows.Next() {
		var g grpRow
		if err := rows.Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears); err != nil {
			return RolloverResult{}, fmt.Errorf("чтение группы для перевода: %w", err)
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return RolloverResult{}, err
	}
	rows.Close()

	res := RolloverResult{
		AcademicYearID:   year.ID,
		AcademicYearName: year.Name,
	}

	for _, g := range groups {
		if allowedGroups != nil {
			if _, ok := allowedGroups[g.ID]; !ok {
				continue
			}
		}
		nextCourse := computeCourse(year.StartYear, g.AdmissionYear)
		limitCourse := g.DurationYears
		if maxCourse >= 1 && maxCourse <= 8 {
			limitCourse = maxCourse
		}
		action := "promote"
		if nextCourse > limitCourse {
			action = "graduate"
		}
		if actionOverrides != nil {
			if ov := actionOverrides[g.ID]; ov == "promote" || ov == "graduate" {
				action = ov
			}
		}
		if action == "graduate" {
			if _, err := tx.Exec(ctx, `UPDATE study_groups SET status = 'graduated', updated_at = now() WHERE id = $1`, g.ID); err != nil {
				return RolloverResult{}, fmt.Errorf("выпуск группы: %w", err)
			}
			tag, err := tx.Exec(ctx, `UPDATE students SET status = 'graduated', updated_at = now() WHERE group_id = $1 AND status = 'studying'`, g.ID)
			if err != nil {
				return RolloverResult{}, fmt.Errorf("выпуск студентов группы: %w", err)
			}
			res.GroupsGraduated++
			res.StudentsGraduated += int(tag.RowsAffected())
			continue
		}

		newName := bumpGroupNameCourse(g.Name, nextCourse)
		hasOverride := false
		if overrides != nil {
			if ov := strings.TrimSpace(overrides[g.ID]); ov != "" {
				newName = ov
				hasOverride = true
			}
		}
		if newName != g.Name {
			var exists bool
			if err := tx.QueryRow(ctx, `
				SELECT EXISTS(
					SELECT 1 FROM study_groups
					WHERE faculty_id = $1 AND name = $2 AND id <> $3
				)
			`, g.FacultyID, newName, g.ID).Scan(&exists); err != nil {
				return RolloverResult{}, fmt.Errorf("проверка уникальности названия группы: %w", err)
			}
			if exists && hasOverride {
				return RolloverResult{}, ErrConflict
			}
			if !exists {
				if _, err := tx.Exec(ctx, `UPDATE study_groups SET name = $2, updated_at = now() WHERE id = $1`, g.ID, newName); err != nil {
					return RolloverResult{}, fmt.Errorf("обновление названия группы: %w", err)
				}
				if _, err := tx.Exec(ctx, `UPDATE group_name_history SET to_date = CURRENT_DATE WHERE group_id = $1 AND to_date IS NULL`, g.ID); err != nil {
					return RolloverResult{}, fmt.Errorf("закрытие истории названия группы: %w", err)
				}
				if _, err := tx.Exec(ctx, `INSERT INTO group_name_history (group_id, name, from_date) VALUES ($1, $2, CURRENT_DATE)`, g.ID, newName); err != nil {
					return RolloverResult{}, fmt.Errorf("запись истории названия группы: %w", err)
				}
			}
		}
		res.GroupsPromoted++
	}

	if err := tx.Commit(ctx); err != nil {
		return RolloverResult{}, fmt.Errorf("фиксация перехода на учебный год: %w", err)
	}
	return res, nil
}
