// Package students реализует ведение студентов и истории их переводов между группами.
package students

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("студент не найден")
	ErrConflict = errors.New("студент с таким номером студенческого уже существует")
)

type Student struct {
	ID                uuid.UUID
	FullName          string
	StudentCardNumber string
	GroupID           uuid.UUID
	IsGroupLeader     bool
	DormitoryID       *uuid.UUID
	DormitoryRoom     *string
	Phone             *string
	Status            string
	IsActive          bool
}

type GroupHistoryEntry struct {
	ID        uuid.UUID
	StudentID uuid.UUID
	GroupID   uuid.UUID
	GroupName string
	FromDate  time.Time
	ToDate    *time.Time
}

type CreateInput struct {
	FullName          string
	StudentCardNumber string
	GroupID           uuid.UUID
	IsGroupLeader     bool
	DormitoryID       *uuid.UUID
	DormitoryRoom     *string
	Phone             *string
}

type UpdateInput struct {
	FullName          *string
	StudentCardNumber *string
	GroupID           *uuid.UUID
	IsGroupLeader     *bool
	DormitoryID       *uuid.UUID
	ClearDormitory    bool
	DormitoryRoom     *string
	Phone             *string
	Status            *string
}

type ListFilter struct {
	FacultyID        *uuid.UUID
	GroupID          *uuid.UUID
	GroupIDs         []uuid.UUID
	FilterByGroupIDs bool
	Status           *string
	LivesInDormitory *bool
	Query            *string
	Limit            int
	Offset           int
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) List(ctx context.Context, groupID *uuid.UUID, limit int) ([]Student, error) {
	return s.ListByScope(ctx, groupID, nil, false, limit)
}

func (s *Service) ListByScope(ctx context.Context, groupID *uuid.UUID, groupIDs []uuid.UUID, filterByGroupIDs bool, limit int) ([]Student, error) {
	items, _, err := s.ListFiltered(ctx, ListFilter{
		GroupID:          groupID,
		GroupIDs:         groupIDs,
		FilterByGroupIDs: filterByGroupIDs,
		Limit:            limit,
	})
	return items, err
}

// ListFiltered возвращает страницу студентов с учётом области видимости и фильтров.
func (s *Service) ListFiltered(ctx context.Context, f ListFilter) ([]Student, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	var qPattern *string
	if f.Query != nil {
		if trimmed := strings.TrimSpace(*f.Query); trimmed != "" {
			p := "%" + trimmed + "%"
			qPattern = &p
		}
	}
	const q = `
		SELECT st.id, st.full_name, st.student_card_number, st.group_id, st.is_group_leader,
		       st.dormitory_id, st.dormitory_room, st.phone, st.status, st.is_active
		FROM students st
		JOIN study_groups sg ON sg.id = st.group_id
		WHERE ($1::uuid IS NULL OR sg.faculty_id = $1)
		  AND ($2::uuid IS NULL OR st.group_id = $2)
		  AND ($3::boolean = false OR st.group_id = ANY($4))
		  AND ($5::text IS NULL OR st.status = $5)
		  AND ($6::boolean IS NULL OR (($6 = true AND st.dormitory_id IS NOT NULL) OR ($6 = false AND st.dormitory_id IS NULL)))
		  AND ($7::text IS NULL OR st.full_name ILIKE $7 OR st.student_card_number ILIKE $7)
		ORDER BY st.full_name ASC, st.id ASC
		LIMIT $8 OFFSET $9
	`
	rows, err := s.pool.Query(ctx, q,
		f.FacultyID, f.GroupID, f.FilterByGroupIDs, f.GroupIDs,
		f.Status, f.LivesInDormitory, qPattern, limit+1, offset,
	)
	if err != nil {
		return nil, false, fmt.Errorf("список студентов: %w", err)
	}
	defer rows.Close()

	var items []Student
	for rows.Next() {
		var st Student
		if err := rows.Scan(
			&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader,
			&st.DormitoryID, &st.DormitoryRoom, &st.Phone, &st.Status, &st.IsActive,
		); err != nil {
			return nil, false, fmt.Errorf("чтение студента: %w", err)
		}
		items = append(items, st)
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

func (s *Service) Get(ctx context.Context, id uuid.UUID) (Student, error) {
	const q = `
		SELECT id, full_name, student_card_number, group_id, is_group_leader,
		       dormitory_id, dormitory_room, phone, status, is_active
		FROM students
		WHERE id = $1
	`
	var st Student
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader,
		&st.DormitoryID, &st.DormitoryRoom, &st.Phone, &st.Status, &st.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Student{}, ErrNotFound
	}
	if err != nil {
		return Student{}, fmt.Errorf("получение студента: %w", err)
	}
	return st, nil
}

func (s *Service) Create(ctx context.Context, in CreateInput) (Student, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Student{}, fmt.Errorf("начало транзакции создания студента: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var st Student
	err = tx.QueryRow(ctx, `
		INSERT INTO students (full_name, student_card_number, group_id, is_group_leader, dormitory_id, dormitory_room, phone)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id, full_name, student_card_number, group_id, is_group_leader,
		          dormitory_id, dormitory_room, phone, status, is_active
	`, in.FullName, in.StudentCardNumber, in.GroupID, in.IsGroupLeader, in.DormitoryID, in.DormitoryRoom, in.Phone).Scan(
		&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader,
		&st.DormitoryID, &st.DormitoryRoom, &st.Phone, &st.Status, &st.IsActive,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return Student{}, ErrConflict
		}
		return Student{}, fmt.Errorf("создание студента: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO student_group_history (student_id, group_id, from_date)
		VALUES ($1, $2, CURRENT_DATE)
	`, st.ID, st.GroupID); err != nil {
		return Student{}, fmt.Errorf("запись истории группы студента: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Student{}, fmt.Errorf("фиксация создания студента: %w", err)
	}
	return st, nil
}

func (s *Service) TransferGroup(ctx context.Context, studentID, newGroupID uuid.UUID) (Student, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Student{}, fmt.Errorf("начало транзакции перевода студента: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, `
		UPDATE student_group_history
		SET to_date = CURRENT_DATE
		WHERE student_id = $1 AND to_date IS NULL
	`, studentID); err != nil {
		return Student{}, fmt.Errorf("закрытие текущей записи истории групп: %w", err)
	}

	var st Student
	err = tx.QueryRow(ctx, `
		UPDATE students
		SET group_id = $2, updated_at = now()
		WHERE id = $1
		RETURNING id, full_name, student_card_number, group_id, is_group_leader,
		          dormitory_id, dormitory_room, phone, status, is_active
	`, studentID, newGroupID).Scan(
		&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader,
		&st.DormitoryID, &st.DormitoryRoom, &st.Phone, &st.Status, &st.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Student{}, ErrNotFound
	}
	if err != nil {
		return Student{}, fmt.Errorf("обновление группы студента: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO student_group_history (student_id, group_id, from_date)
		VALUES ($1, $2, CURRENT_DATE)
	`, studentID, newGroupID); err != nil {
		return Student{}, fmt.Errorf("добавление новой записи истории групп: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return Student{}, fmt.Errorf("фиксация перевода студента: %w", err)
	}
	return st, nil
}

func (s *Service) ListGroupHistory(ctx context.Context, studentID uuid.UUID) ([]GroupHistoryEntry, error) {
	const q = `
		SELECT h.id, h.student_id, h.group_id, g.name, h.from_date, h.to_date
		FROM student_group_history h
		JOIN study_groups g ON g.id = h.group_id
		WHERE h.student_id = $1
		ORDER BY h.from_date DESC, h.created_at DESC
	`
	rows, err := s.pool.Query(ctx, q, studentID)
	if err != nil {
		return nil, fmt.Errorf("история групп студента: %w", err)
	}
	defer rows.Close()

	var items []GroupHistoryEntry
	for rows.Next() {
		var e GroupHistoryEntry
		if err := rows.Scan(&e.ID, &e.StudentID, &e.GroupID, &e.GroupName, &e.FromDate, &e.ToDate); err != nil {
			return nil, fmt.Errorf("чтение истории групп студента: %w", err)
		}
		items = append(items, e)
	}
	return items, rows.Err()
}

func (s *Service) Update(ctx context.Context, id uuid.UUID, in UpdateInput) (Student, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Student{}, fmt.Errorf("начало транзакции обновления студента: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentGroupID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT group_id FROM students WHERE id = $1 FOR UPDATE`, id).Scan(&currentGroupID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Student{}, ErrNotFound
		}
		return Student{}, fmt.Errorf("блокировка студента: %w", err)
	}

	if in.GroupID != nil && *in.GroupID != currentGroupID {
		if _, err := tx.Exec(ctx, `
			UPDATE student_group_history
			SET to_date = CURRENT_DATE
			WHERE student_id = $1 AND to_date IS NULL
		`, id); err != nil {
			return Student{}, fmt.Errorf("закрытие текущей записи истории групп: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO student_group_history (student_id, group_id, from_date)
			VALUES ($1, $2, CURRENT_DATE)
		`, id, *in.GroupID); err != nil {
			return Student{}, fmt.Errorf("добавление новой записи истории групп: %w", err)
		}
	}

	const q = `
		UPDATE students
		SET full_name = COALESCE($2, full_name),
		    student_card_number = COALESCE($3, student_card_number),
		    group_id = COALESCE($4, group_id),
		    is_group_leader = COALESCE($5, is_group_leader),
		    dormitory_id = CASE WHEN $6 THEN NULL ELSE COALESCE($7, dormitory_id) END,
		    dormitory_room = CASE WHEN $6 THEN NULL ELSE COALESCE($8, dormitory_room) END,
		    phone = COALESCE($9, phone),
		    status = COALESCE($10, status),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, full_name, student_card_number, group_id, is_group_leader,
		          dormitory_id, dormitory_room, phone, status, is_active
	`
	var st Student
	err = tx.QueryRow(ctx, q,
		id, in.FullName, in.StudentCardNumber, in.GroupID, in.IsGroupLeader,
		in.ClearDormitory, in.DormitoryID, in.DormitoryRoom, in.Phone, in.Status,
	).Scan(
		&st.ID, &st.FullName, &st.StudentCardNumber, &st.GroupID, &st.IsGroupLeader,
		&st.DormitoryID, &st.DormitoryRoom, &st.Phone, &st.Status, &st.IsActive,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Student{}, ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return Student{}, ErrConflict
	}
	if err != nil {
		return Student{}, fmt.Errorf("обновление студента: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return Student{}, fmt.Errorf("фиксация обновления студента: %w", err)
	}
	return st, nil
}
