// Package reports реализует отчёты о посещаемости, снимок состава, состояния unmarked,
// цепочку утверждения замдекан → декан → ректорат, возврат с комментарием и пакетное утверждение
// (проектный документ §4.3, §4.7, ADR 0010, ADR 0011).
package reports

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

const (
	StatusDraft       = "draft"
	StatusAtDean      = "at_dean"
	StatusAtRectorate = "at_rectorate"
	StatusApproved    = "approved"
	StatusReturned    = "returned"

	StatePresent  = "present"
	StateAbsent   = "absent"
	StateUnmarked = "unmarked"

	maxBackdateDays = 7
)

var (
	ErrNotFound          = errors.New("отчёт не найден")
	ErrAlreadyExists     = errors.New("отчёт для этой группы, типа и даты уже существует")
	ErrForbidden         = errors.New("недостаточно прав для операции с отчётом")
	ErrInvalidTransition = errors.New("недопустимый переход статуса отчёта")
	ErrHasUnmarked       = errors.New("в отчёте остались студенты в состоянии unmarked")
	ErrInvalidDate       = errors.New("недопустимая дата отчёта")
	ErrEmptyComment      = errors.New("комментарий обязателен")
)

type CreateInput struct {
	ID           *uuid.UUID
	ReportTypeID uuid.UUID
	GroupID      uuid.UUID
	ReportDate   time.Time
	Title        string
	AuthorID     uuid.UUID
}

type ItemPatch struct {
	StudentID        uuid.UUID
	State            string
	ReasonID         *uuid.UUID
	Comment          *string
	DocumentProvided bool
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Create создаёт черновик отчёта и фиксирует снимок активных студентов группы (ADR 0010).
func (s *Service) Create(ctx context.Context, in CreateInput) (uuid.UUID, error) {
	today := time.Now().UTC().Truncate(24 * time.Hour)
	repDate := in.ReportDate.UTC().Truncate(24 * time.Hour)
	if repDate.After(today) || repDate.Before(today.AddDate(0, 0, -maxBackdateDays)) {
		return uuid.Nil, ErrInvalidDate
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("начало транзакции создания отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dormitoryOnly bool
	if err := tx.QueryRow(ctx, `SELECT dormitory_only FROM report_types WHERE id = $1 AND is_active = true`, in.ReportTypeID).Scan(&dormitoryOnly); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("проверка типа отчёта: %w", err)
	}

	var facultyID uuid.UUID
	var shift string
	if err := tx.QueryRow(ctx, `SELECT faculty_id, shift FROM study_groups WHERE id = $1 AND status = 'active'`, in.GroupID).Scan(&facultyID, &shift); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("проверка учебной группы: %w", err)
	}

	reportID := uuid.New()
	if in.ID != nil && *in.ID != uuid.Nil {
		reportID = *in.ID
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO reports (id, report_type_id, group_id, faculty_id, report_date, shift, title, author_id, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft')
	`, reportID, in.ReportTypeID, in.GroupID, facultyID, repDate, shift, in.Title, in.AuthorID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return uuid.Nil, ErrAlreadyExists
		}
		return uuid.Nil, fmt.Errorf("создание отчёта: %w", err)
	}

	// Снимок состава: только студенты со статусом studying и активные (для вечерней проверки — проживающие в общежитии).
	_, err = tx.Exec(ctx, `
		INSERT INTO report_items (report_id, student_id, state)
		SELECT $1, id, 'present'
		FROM students
		WHERE group_id = $2
		  AND status = 'studying'
		  AND is_active = true
		  AND ($3 = false OR dormitory_id IS NOT NULL)
	`, reportID, in.GroupID, dormitoryOnly)
	if err != nil {
		return uuid.Nil, fmt.Errorf("создание снимка состава отчёта: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action)
		VALUES ($1, $2, 'created')
	`, reportID, in.AuthorID); err != nil {
		return uuid.Nil, fmt.Errorf("запись истории создания отчёта: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("фиксация создания отчёта: %w", err)
	}
	return reportID, nil
}

// UpdateItems обновляет строки отчёта с проверкой ADR 0011 (черновик правит только автор).
func (s *Service) UpdateItems(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role, patches []ItemPatch) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции правки отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	var authorID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT status, author_id FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status, &authorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("блокировка отчёта: %w", err)
	}

	if !canEditReport(status, authorID, actorID, actorRole) {
		if status == StatusApproved {
			return ErrInvalidTransition
		}
		return ErrForbidden
	}

	for _, p := range patches {
		_, err := tx.Exec(ctx, `
			UPDATE report_items
			SET state = $3, reason_id = $4, comment = $5, document_provided = $6, updated_at = now()
			WHERE report_id = $1 AND student_id = $2
		`, reportID, p.StudentID, p.State, p.ReasonID, p.Comment, p.DocumentProvided)
		if err != nil {
			return fmt.Errorf("обновление строки отчёта: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reports SET updated_at = now() WHERE id = $1
	`, reportID); err != nil {
		return fmt.Errorf("обновление времени отчёта: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action)
		VALUES ($1, $2, 'items_updated')
	`, reportID, actorID); err != nil {
		return fmt.Errorf("запись истории правки отчёта: %w", err)
	}

	return tx.Commit(ctx)
}

// Submit отправляет отчёт по цепочке: замдекан → at_dean, декан → at_rectorate, ректорат → approved (§4.3).
func (s *Service) Submit(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("начало транзакции отправки отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	var authorID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT status, author_id FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status, &authorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("блокировка отчёта для отправки: %w", err)
	}

	if (status != StatusDraft && status != StatusReturned) || authorID != actorID {
		return "", ErrInvalidTransition
	}

	if err := ensureNoUnmarked(ctx, tx, reportID); err != nil {
		return "", err
	}

	nextStatus := nextStatusOnSubmit(actorRole)
	var approvedAt *time.Time
	if nextStatus == StatusApproved {
		now := time.Now().UTC()
		approvedAt = &now
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reports
		SET status = $2, return_comment = NULL, submitted_at = now(), approved_at = COALESCE($3, approved_at), updated_at = now()
		WHERE id = $1
	`, reportID, nextStatus, approvedAt); err != nil {
		return "", fmt.Errorf("смена статуса при отправке: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action)
		VALUES ($1, $2, 'submitted')
	`, reportID, actorID); err != nil {
		return "", fmt.Errorf("запись истории отправки: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("фиксация отправки отчёта: %w", err)
	}
	return nextStatus, nil
}

// Approve утверждает отчёт на текущей стадии (at_dean → at_rectorate, at_rectorate → approved).
func (s *Service) Approve(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("начало транзакции утверждения: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", ErrNotFound
		}
		return "", fmt.Errorf("блокировка отчёта для утверждения: %w", err)
	}

	nextStatus, ok := nextStatusOnApprove(status, actorRole)
	if !ok {
		return "", ErrForbidden
	}

	if err := ensureNoUnmarked(ctx, tx, reportID); err != nil {
		return "", err
	}

	var approvedAt *time.Time
	if nextStatus == StatusApproved {
		now := time.Now().UTC()
		approvedAt = &now
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reports
		SET status = $2, approved_at = COALESCE($3, approved_at), updated_at = now()
		WHERE id = $1
	`, reportID, nextStatus, approvedAt); err != nil {
		return "", fmt.Errorf("обновление статуса при утверждении: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action)
		VALUES ($1, $2, 'approved')
	`, reportID, actorID); err != nil {
		return "", fmt.Errorf("запись истории утверждения: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("фиксация утверждения: %w", err)
	}
	return nextStatus, nil
}

// Return возвращает отчёт автору с обязательным комментарием.
func (s *Service) Return(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role, comment string) error {
	if len(comment) < 3 {
		return ErrEmptyComment
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции возврата: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("блокировка отчёта для возврата: %w", err)
	}

	if _, ok := nextStatusOnApprove(status, actorRole); !ok {
		return ErrForbidden
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reports
		SET status = 'returned', return_comment = $2, updated_at = now()
		WHERE id = $1
	`, reportID, comment); err != nil {
		return fmt.Errorf("возврат отчёта: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action, comment)
		VALUES ($1, $2, 'returned', $3)
	`, reportID, actorID, comment); err != nil {
		return fmt.Errorf("запись истории возврата: %w", err)
	}

	return tx.Commit(ctx)
}

// BatchApprove утверждает набор отчётов, пропуская те, где есть unmarked или неподходящая стадия.
func (s *Service) BatchApprove(ctx context.Context, reportIDs []uuid.UUID, actorID uuid.UUID, actorRole platformauth.Role) (approved, skipped []uuid.UUID) {
	for _, id := range reportIDs {
		if _, err := s.Approve(ctx, id, actorID, actorRole); err != nil {
			skipped = append(skipped, id)
		} else {
			approved = append(approved, id)
		}
	}
	return approved, skipped
}

func ensureNoUnmarked(ctx context.Context, tx pgx.Tx, reportID uuid.UUID) error {
	var unmarked int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM report_items WHERE report_id = $1 AND state = 'unmarked'`, reportID).Scan(&unmarked); err != nil {
		return fmt.Errorf("проверка строк unmarked: %w", err)
	}
	if unmarked > 0 {
		return ErrHasUnmarked
	}
	return nil
}

func canEditReport(status string, authorID, actorID uuid.UUID, role platformauth.Role) bool {
	switch status {
	case StatusDraft, StatusReturned:
		return authorID == actorID
	case StatusAtDean:
		return platformauth.HasPermission(role, platformauth.PermReportsApproveDean)
	case StatusAtRectorate:
		return platformauth.HasPermission(role, platformauth.PermReportsApproveRectorate)
	default:
		return false
	}
}

func nextStatusOnSubmit(role platformauth.Role) string {
	switch role {
	case platformauth.RoleAdmin, platformauth.RoleRector, platformauth.RoleProrector, platformauth.RoleRectorateStaff:
		return StatusApproved
	case platformauth.RoleDean:
		return StatusAtRectorate
	case platformauth.RoleViceDean, platformauth.RoleTeacher:
		return StatusAtDean
	default:
		return StatusAtDean
	}
}

func nextStatusOnApprove(status string, role platformauth.Role) (string, bool) {
	switch status {
	case StatusAtDean:
		if platformauth.HasPermission(role, platformauth.PermReportsApproveDean) {
			return StatusAtRectorate, true
		}
	case StatusAtRectorate:
		if platformauth.HasPermission(role, platformauth.PermReportsApproveRectorate) {
			return StatusApproved, true
		}
	}
	return "", false
}
