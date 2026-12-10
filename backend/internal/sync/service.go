// Package sync реализует дельта-синхронизацию справочников и структуры для офлайн-клиентов.
package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

// ChangesInput задаёт параметры выгрузки дельты для текущего пользователя.
type ChangesInput struct {
	UpdatedSince *time.Time
	Scope        platformauth.Scope
	FacultyID    *uuid.UUID
	CuratorID    *uuid.UUID
}

type Faculty struct {
	ID                   uuid.UUID
	Code                 string
	Name                 string
	IsActive             bool
	DormitoryCheckMode   *string
	DefaultDurationYears *int
	UpdatedAt            time.Time
}

type Dormitory struct {
	ID        uuid.UUID
	Name      string
	IsActive  bool
	UpdatedAt time.Time
}

type AcademicYear struct {
	ID        uuid.UUID
	Name      string
	StartYear int
	StartsAt  time.Time
	EndsAt    time.Time
	IsCurrent bool
	UpdatedAt time.Time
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
	UpdatedAt              time.Time
}

type Student struct {
	ID                uuid.UUID
	FullName          string
	StudentCardNumber string
	GroupID           uuid.UUID
	IsGroupLeader     bool
	DormitoryID       *uuid.UUID
	DormitoryRoom     *string
	Status            string
	IsActive          bool
	UpdatedAt         time.Time
}

type ReportType struct {
	ID                  uuid.UUID
	Code                string
	Name                string
	FacultyID           *uuid.UUID
	RequiresTitle       bool
	DormitoryOnly       bool
	ExpectedDaily       bool
	DueTime             *string
	Weekdays            []int
	AllowMultiplePerDay bool
	IsActive            bool
	UpdatedAt           time.Time
}

type AbsenceReason struct {
	ID               uuid.UUID
	Code             string
	Name             string
	RequiresDocument bool
	RequiresComment  bool
	CountsAsAbsence  bool
	SortOrder        int
	IsActive         bool
	UpdatedAt        time.Time
}

type ChangesResult struct {
	ServerTime     time.Time
	FullSync       bool
	Faculties      []Faculty
	Dormitories    []Dormitory
	AcademicYears  []AcademicYear
	StudyGroups    []StudyGroup
	Students       []Student
	ReportTypes    []ReportType
	AbsenceReasons []AbsenceReason
}

// Service предоставляет снимок и инкрементальные изменения для офлайн-кеша мобильного приложения.
type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Changes(ctx context.Context, in ChangesInput) (ChangesResult, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return ChangesResult{}, fmt.Errorf("начало транзакции синхронизации: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var serverTime time.Time
	if err := tx.QueryRow(ctx, `SELECT now() AT TIME ZONE 'UTC'`).Scan(&serverTime); err != nil {
		return ChangesResult{}, fmt.Errorf("чтение серверного времени: %w", err)
	}
	serverTime = serverTime.UTC()

	var currentStartYear int
	if err := tx.QueryRow(ctx, `SELECT start_year FROM academic_years WHERE is_current = true LIMIT 1`).Scan(&currentStartYear); err != nil {
		currentStartYear = serverTime.Year()
	}

	res := ChangesResult{
		ServerTime:     serverTime,
		FullSync:       in.UpdatedSince == nil,
		Faculties:      []Faculty{},
		Dormitories:    []Dormitory{},
		AcademicYears:  []AcademicYear{},
		StudyGroups:    []StudyGroup{},
		Students:       []Student{},
		ReportTypes:    []ReportType{},
		AbsenceReasons: []AbsenceReason{},
	}

	var scopeFacultyID *uuid.UUID
	var scopeCuratorID *uuid.UUID
	switch in.Scope {
	case platformauth.ScopeFaculty:
		if in.FacultyID == nil {
			return res, nil
		}
		scopeFacultyID = in.FacultyID
	case platformauth.ScopeOwnGroups:
		if in.CuratorID == nil {
			return res, nil
		}
		scopeCuratorID = in.CuratorID
	case platformauth.ScopeAll:
	}

	var sinceUTC *time.Time
	if in.UpdatedSince != nil {
		u := in.UpdatedSince.UTC()
		sinceUTC = &u
	}

	if res.Faculties, err = loadFaculties(ctx, tx, sinceUTC, scopeFacultyID); err != nil {
		return ChangesResult{}, err
	}
	if res.Dormitories, err = loadDormitories(ctx, tx, sinceUTC); err != nil {
		return ChangesResult{}, err
	}
	if res.AcademicYears, err = loadAcademicYears(ctx, tx, sinceUTC); err != nil {
		return ChangesResult{}, err
	}
	if res.StudyGroups, err = loadStudyGroups(ctx, tx, sinceUTC, scopeFacultyID, scopeCuratorID, currentStartYear); err != nil {
		return ChangesResult{}, err
	}
	if res.Students, err = loadStudents(ctx, tx, sinceUTC, scopeFacultyID, scopeCuratorID); err != nil {
		return ChangesResult{}, err
	}
	if res.ReportTypes, err = loadReportTypes(ctx, tx, sinceUTC, scopeFacultyID); err != nil {
		return ChangesResult{}, err
	}
	if res.AbsenceReasons, err = loadAbsenceReasons(ctx, tx, sinceUTC); err != nil {
		return ChangesResult{}, err
	}
	return res, nil
}

func loadFaculties(ctx context.Context, tx pgx.Tx, since *time.Time, scopeFacultyID *uuid.UUID) ([]Faculty, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, code, name, is_active, dormitory_check_mode, default_duration_years, updated_at
		FROM faculties
		WHERE ($1::timestamptz IS NULL OR updated_at > $1)
		  AND ($2::uuid IS NULL OR id = $2)
		ORDER BY name ASC
	`, since, scopeFacultyID)
	if err != nil {
		return nil, fmt.Errorf("синхронизация факультетов: %w", err)
	}
	defer rows.Close()
	out := []Faculty{}
	for rows.Next() {
		var f Faculty
		if err := rows.Scan(&f.ID, &f.Code, &f.Name, &f.IsActive, &f.DormitoryCheckMode, &f.DefaultDurationYears, &f.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение факультета для синхронизации: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func loadDormitories(ctx context.Context, tx pgx.Tx, since *time.Time) ([]Dormitory, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, is_active, updated_at
		FROM dormitories
		WHERE ($1::timestamptz IS NULL OR updated_at > $1)
		ORDER BY name ASC
	`, since)
	if err != nil {
		return nil, fmt.Errorf("синхронизация общежитий: %w", err)
	}
	defer rows.Close()
	out := []Dormitory{}
	for rows.Next() {
		var d Dormitory
		if err := rows.Scan(&d.ID, &d.Name, &d.IsActive, &d.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение общежития для синхронизации: %w", err)
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func loadAcademicYears(ctx context.Context, tx pgx.Tx, since *time.Time) ([]AcademicYear, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, start_year, starts_at, ends_at, is_current, updated_at
		FROM academic_years
		WHERE ($1::timestamptz IS NULL OR updated_at > $1)
		ORDER BY start_year DESC
	`, since)
	if err != nil {
		return nil, fmt.Errorf("синхронизация учебных годов: %w", err)
	}
	defer rows.Close()
	out := []AcademicYear{}
	for rows.Next() {
		var y AcademicYear
		if err := rows.Scan(&y.ID, &y.Name, &y.StartYear, &y.StartsAt, &y.EndsAt, &y.IsCurrent, &y.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение учебного года для синхронизации: %w", err)
		}
		out = append(out, y)
	}
	return out, rows.Err()
}

func loadStudyGroups(
	ctx context.Context,
	tx pgx.Tx,
	since *time.Time,
	scopeFacultyID, scopeCuratorID *uuid.UUID,
	currentStartYear int,
) ([]StudyGroup, error) {
	rows, err := tx.Query(ctx, `
		SELECT sg.id, sg.faculty_id, sg.name, sg.admission_year, sg.duration_years,
		       COALESCE(sg.duration_years, f.default_duration_years, (SELECT default_duration_years FROM institution_settings WHERE id = 1), 5)::int AS effective_duration_years,
		       sg.shift, sg.curator_id, sg.status, sg.updated_at
		FROM study_groups sg
		JOIN faculties f ON f.id = sg.faculty_id
		WHERE ($1::timestamptz IS NULL OR sg.updated_at > $1)
		  AND ($2::uuid IS NULL OR sg.faculty_id = $2)
		  AND ($3::uuid IS NULL OR sg.curator_id = $3)
		ORDER BY sg.name ASC
	`, since, scopeFacultyID, scopeCuratorID)
	if err != nil {
		return nil, fmt.Errorf("синхронизация групп: %w", err)
	}
	defer rows.Close()
	out := []StudyGroup{}
	for rows.Next() {
		var g StudyGroup
		if err := rows.Scan(&g.ID, &g.FacultyID, &g.Name, &g.AdmissionYear, &g.DurationYears, &g.EffectiveDurationYears, &g.Shift, &g.CuratorID, &g.Status, &g.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение группы для синхронизации: %w", err)
		}
		c := currentStartYear - g.AdmissionYear + 1
		if c < 1 {
			c = 1
		}
		g.Course = c
		out = append(out, g)
	}
	return out, rows.Err()
}

func loadStudents(
	ctx context.Context,
	tx pgx.Tx,
	since *time.Time,
	scopeFacultyID, scopeCuratorID *uuid.UUID,
) ([]Student, error) {
	// Поле phone намеренно не выбирается для офлайн-кеша (требование §5).
	rows, err := tx.Query(ctx, `
		SELECT st.id, st.full_name, st.student_card_number, st.group_id, st.is_group_leader,
		       st.dormitory_id, st.dormitory_room, st.status, st.is_active, st.updated_at
		FROM students st
		JOIN study_groups sg ON sg.id = st.group_id
		WHERE ($1::timestamptz IS NULL OR st.updated_at > $1)
		  AND ($2::uuid IS NULL OR sg.faculty_id = $2)
		  AND ($3::uuid IS NULL OR sg.curator_id = $3)
		ORDER BY st.full_name ASC
	`, since, scopeFacultyID, scopeCuratorID)
	if err != nil {
		return nil, fmt.Errorf("синхронизация студентов: %w", err)
	}
	defer rows.Close()
	out := []Student{}
	for rows.Next() {
		var st Student
		if err := rows.Scan(&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader, &st.DormitoryID, &st.DormitoryRoom, &st.Status, &st.IsActive, &st.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение студента для синхронизации: %w", err)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

func loadReportTypes(ctx context.Context, tx pgx.Tx, since *time.Time, scopeFacultyID *uuid.UUID) ([]ReportType, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, code, name, faculty_id, requires_title, dormitory_only, expected_daily, due_time, weekdays, allow_multiple_per_day, is_active, updated_at
		FROM report_types
		WHERE ($1::timestamptz IS NULL OR updated_at > $1)
		  AND ($2::uuid IS NULL OR faculty_id IS NULL OR faculty_id = $2)
		ORDER BY sort_order ASC, name ASC
	`, since, scopeFacultyID)
	if err != nil {
		return nil, fmt.Errorf("синхронизация типов отчётов: %w", err)
	}
	defer rows.Close()
	out := []ReportType{}
	for rows.Next() {
		var rt ReportType
		var rawDays []int16
		if err := rows.Scan(&rt.ID, &rt.Code, &rt.Name, &rt.FacultyID, &rt.RequiresTitle, &rt.DormitoryOnly, &rt.ExpectedDaily, &rt.DueTime, &rawDays, &rt.AllowMultiplePerDay, &rt.IsActive, &rt.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение типа отчёта для синхронизации: %w", err)
		}
		rt.Weekdays = make([]int, 0, len(rawDays))
		for _, d := range rawDays {
			rt.Weekdays = append(rt.Weekdays, int(d))
		}
		out = append(out, rt)
	}
	return out, rows.Err()
}

func loadAbsenceReasons(ctx context.Context, tx pgx.Tx, since *time.Time) ([]AbsenceReason, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, code, name, requires_document, requires_comment, counts_as_absence, sort_order, is_active, updated_at
		FROM absence_reasons
		WHERE ($1::timestamptz IS NULL OR updated_at > $1)
		ORDER BY sort_order ASC, name ASC
	`, since)
	if err != nil {
		return nil, fmt.Errorf("синхронизация причин отсутствия: %w", err)
	}
	defer rows.Close()
	out := []AbsenceReason{}
	for rows.Next() {
		var r AbsenceReason
		if err := rows.Scan(&r.ID, &r.Code, &r.Name, &r.RequiresDocument, &r.RequiresComment, &r.CountsAsAbsence, &r.SortOrder, &r.IsActive, &r.UpdatedAt); err != nil {
			return nil, fmt.Errorf("чтение причины отсутствия для синхронизации: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
