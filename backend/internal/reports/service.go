// Package reports реализует отчёты о посещаемости, снимок состава, состояния unmarked,
// цепочку утверждения замдекан → декан → ректорат, возврат с комментарием и пакетное утверждение
// (проектный документ §4.3, §4.7, ADR 0010, ADR 0011).
package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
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

	defaultMaxBackdateDays = 7
)

var ashgabatTZ = time.FixedZone("Asia/Ashgabat", 5*3600)

var (
	ErrNotFound          = errors.New("отчёт не найден")
	ErrAlreadyExists     = errors.New("отчёт для этой группы, типа и даты уже существует")
	ErrForbidden         = errors.New("недостаточно прав для операции с отчётом")
	ErrInvalidTransition = errors.New("недопустимый переход статуса отчёта")
	ErrHasUnmarked       = errors.New("в отчёте остались студенты в состоянии unmarked")
	ErrInvalidDate       = errors.New("недопустимая дата отчёта")
	ErrEmptyComment      = errors.New("комментарий обязателен")
	ErrValidation        = errors.New("ошибка валидации строк отчёта")
	ErrReportTypeInUse   = errors.New("нельзя удалить тип проверки, по которому уже существуют отчёты")
)

// AlreadyExistsError возвращает идентификатор уже созданного отчёта (ADR 0011).
type AlreadyExistsError struct {
	ExistingID uuid.UUID
}

func (e *AlreadyExistsError) Error() string {
	return fmt.Sprintf("%s (%s)", ErrAlreadyExists.Error(), e.ExistingID)
}

func (e *AlreadyExistsError) Unwrap() error { return ErrAlreadyExists }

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

type institutionRule struct {
	MaxBackdateDays   int
	AllowAdhocReports bool
	Location          *time.Location
}

func (s *Service) loadInstitutionRule(ctx context.Context) institutionRule {
	rule := institutionRule{
		MaxBackdateDays:   defaultMaxBackdateDays,
		AllowAdhocReports: true,
		Location:          ashgabatTZ,
	}
	var days int
	var allowAdhoc bool
	var tz string
	if err := s.pool.QueryRow(ctx, `
		SELECT max_backdate_days, allow_adhoc_reports, timezone
		FROM institution_settings
		WHERE id = 1
	`).Scan(&days, &allowAdhoc, &tz); err == nil {
		if days >= 0 {
			rule.MaxBackdateDays = days
		}
		rule.AllowAdhocReports = allowAdhoc
		rule.Location = settings.LoadLocationOrDefault(tz)
	}
	return rule
}

func isoWeekday(d time.Time) int16 {
	switch d.Weekday() {
	case time.Monday:
		return 1
	case time.Tuesday:
		return 2
	case time.Wednesday:
		return 3
	case time.Thursday:
		return 4
	case time.Friday:
		return 5
	case time.Saturday:
		return 6
	case time.Sunday:
		return 7
	default:
		return 1
	}
}

func containsWeekday(days []int16, target int16) bool {
	for _, d := range days {
		if d == target {
			return true
		}
	}
	return false
}

// Create создаёт черновик отчёта и фиксирует снимок активных студентов группы (ADR 0010).
func (s *Service) Create(ctx context.Context, in CreateInput) (uuid.UUID, error) {
	rule := s.loadInstitutionRule(ctx)
	nowLocal := time.Now().In(rule.Location)
	today := time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)
	repDate := time.Date(in.ReportDate.Year(), in.ReportDate.Month(), in.ReportDate.Day(), 0, 0, 0, 0, time.UTC)
	if repDate.After(today) || repDate.Before(today.AddDate(0, 0, -rule.MaxBackdateDays)) {
		return uuid.Nil, ErrInvalidDate
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("начало транзакции создания отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var dormitoryOnly, requiresTitle, expectedDaily, allowMultiple bool
	var rtFacultyID *uuid.UUID
	var weekdays []int16
	if err := tx.QueryRow(ctx, `
		SELECT dormitory_only, requires_title, expected_daily, faculty_id, weekdays, allow_multiple_per_day
		FROM report_types
		WHERE id = $1 AND is_active = true
	`, in.ReportTypeID).Scan(&dormitoryOnly, &requiresTitle, &expectedDaily, &rtFacultyID, &weekdays, &allowMultiple); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("проверка типа отчёта: %w", err)
	}
	if !expectedDaily && !rule.AllowAdhocReports {
		return uuid.Nil, fmt.Errorf("%w: внеплановые отчёты отключены в настройках университета", ErrValidation)
	}
	if expectedDaily && !dormitoryOnly && len(weekdays) > 0 && !containsWeekday(weekdays, isoWeekday(repDate)) {
		var calWorking bool
		calErr := tx.QueryRow(ctx, `SELECT is_working_day FROM academic_calendar WHERE date = $1`, repDate).Scan(&calWorking)
		if calErr != nil || !calWorking {
			return uuid.Nil, fmt.Errorf("%w: выбранный тип проверки не проводится в этот день недели", ErrValidation)
		}
	}

	trimmedTitle := strings.TrimSpace(in.Title)
	if requiresTitle && trimmedTitle == "" {
		return uuid.Nil, fmt.Errorf("%w: для данного типа отчёта обязательно название", ErrValidation)
	}

	var facultyID uuid.UUID
	var shift string
	if err := tx.QueryRow(ctx, `SELECT faculty_id, shift FROM study_groups WHERE id = $1 AND status = 'active'`, in.GroupID).Scan(&facultyID, &shift); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("проверка учебной группы: %w", err)
	}
	if rtFacultyID != nil && *rtFacultyID != facultyID {
		return uuid.Nil, fmt.Errorf("%w: выбранный тип проверки не относится к факультету группы", ErrValidation)
	}
	if !allowMultiple {
		var existingID uuid.UUID
		err := tx.QueryRow(ctx, `
			SELECT id FROM reports
			WHERE group_id = $1 AND report_type_id = $2 AND report_date = $3
			LIMIT 1
		`, in.GroupID, in.ReportTypeID, repDate).Scan(&existingID)
		if err == nil {
			return uuid.Nil, &AlreadyExistsError{ExistingID: existingID}
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("проверка уникальности отчёта: %w", err)
		}
	}

	reportID := uuid.New()
	if in.ID != nil && *in.ID != uuid.Nil {
		reportID = *in.ID
	}

	_, err = tx.Exec(ctx, `
		INSERT INTO reports (id, report_type_id, group_id, faculty_id, report_date, shift, title, author_id, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'draft')
	`, reportID, in.ReportTypeID, in.GroupID, facultyID, repDate, shift, trimmedTitle, in.AuthorID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			_ = tx.Rollback(ctx)
			var existingID uuid.UUID
			if qErr := s.pool.QueryRow(ctx, `
				SELECT id FROM reports
				WHERE group_id = $1 AND report_type_id = $2 AND report_date = $3 AND title = $4
				LIMIT 1
			`, in.GroupID, in.ReportTypeID, repDate, trimmedTitle).Scan(&existingID); qErr == nil {
				return uuid.Nil, &AlreadyExistsError{ExistingID: existingID}
			}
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

// HistoryDiffItem описывает одно изменённое поле строки отчёта для истории и аудита (§4.3).
type HistoryDiffItem struct {
	StudentID   uuid.UUID `json:"student_id"`
	StudentName string    `json:"student_name"`
	Field       string    `json:"field"`
	OldValue    *string   `json:"old_value,omitempty"`
	NewValue    *string   `json:"new_value,omitempty"`
}

// UpdateItems обновляет строки отчёта с проверкой ADR 0011 (черновик правит только автор)
// и сохраняет постатейный diff старых и новых значений в report_history (§4.3).
func (s *Service) UpdateItems(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role, patches []ItemPatch) ([]HistoryDiffItem, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("начало транзакции правки отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	var authorID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT status, author_id FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status, &authorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, fmt.Errorf("блокировка отчёта: %w", err)
	}

	if !canEditReport(status, authorID, actorID, actorRole) {
		if status == StatusApproved {
			return nil, ErrInvalidTransition
		}
		return nil, ErrForbidden
	}

	normalized, err := validateItemPatches(ctx, tx, patches)
	if err != nil {
		return nil, err
	}

	var diffs []HistoryDiffItem
	for _, p := range normalized {
		var studentName, oldState string
		var oldReasonID *uuid.UUID
		var oldReasonName, oldComment *string
		var oldDoc bool
		err := tx.QueryRow(ctx, `
			SELECT st.full_name, ri.state, ri.reason_id, ar.name, ri.comment, ri.document_provided
			FROM report_items ri
			JOIN students st ON st.id = ri.student_id
			LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
			WHERE ri.report_id = $1 AND ri.student_id = $2
			FOR UPDATE OF ri
		`, reportID, p.StudentID).Scan(&studentName, &oldState, &oldReasonID, &oldReasonName, &oldComment, &oldDoc)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("чтение текущей строки отчёта: %w", err)
		}

		var newReasonName *string
		if p.ReasonID != nil {
			var rName string
			if err := tx.QueryRow(ctx, `SELECT name FROM absence_reasons WHERE id = $1`, *p.ReasonID).Scan(&rName); err == nil {
				newReasonName = &rName
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("чтение причины отсутствия: %w", err)
			}
		}

		if oldState != p.State {
			diffs = append(diffs, HistoryDiffItem{
				StudentID:   p.StudentID,
				StudentName: studentName,
				Field:       "state",
				OldValue:    strPtr(oldState),
				NewValue:    strPtr(p.State),
			})
		}
		if !equalUUIDPtr(oldReasonID, p.ReasonID) {
			diffs = append(diffs, HistoryDiffItem{
				StudentID:   p.StudentID,
				StudentName: studentName,
				Field:       "reason",
				OldValue:    oldReasonName,
				NewValue:    newReasonName,
			})
		}
		if !equalStrPtr(oldComment, p.Comment) {
			diffs = append(diffs, HistoryDiffItem{
				StudentID:   p.StudentID,
				StudentName: studentName,
				Field:       "comment",
				OldValue:    oldComment,
				NewValue:    p.Comment,
			})
		}
		if oldDoc != p.DocumentProvided {
			diffs = append(diffs, HistoryDiffItem{
				StudentID:   p.StudentID,
				StudentName: studentName,
				Field:       "document_provided",
				OldValue:    boolStrPtr(oldDoc),
				NewValue:    boolStrPtr(p.DocumentProvided),
			})
		}

		_, err = tx.Exec(ctx, `
			UPDATE report_items
			SET state = $3, reason_id = $4, comment = $5, document_provided = $6, updated_at = now()
			WHERE report_id = $1 AND student_id = $2
		`, reportID, p.StudentID, p.State, p.ReasonID, p.Comment, p.DocumentProvided)
		if err != nil {
			return nil, fmt.Errorf("обновление строки отчёта: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE reports SET updated_at = now() WHERE id = $1
	`, reportID); err != nil {
		return nil, fmt.Errorf("обновление времени отчёта: %w", err)
	}

	var diffJSON []byte
	if len(diffs) > 0 {
		diffJSON, err = json.Marshal(diffs)
		if err != nil {
			return nil, fmt.Errorf("сериализация diff отчёта: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action, diff_json)
		VALUES ($1, $2, 'items_updated', $3)
	`, reportID, actorID, diffJSON); err != nil {
		return nil, fmt.Errorf("запись истории правки отчёта: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return diffs, nil
}

func validateItemPatches(ctx context.Context, tx pgx.Tx, patches []ItemPatch) ([]ItemPatch, error) {
	if len(patches) == 0 {
		return nil, fmt.Errorf("%w: список строк пуст", ErrValidation)
	}
	out := make([]ItemPatch, 0, len(patches))
	for _, p := range patches {
		switch p.State {
		case StatePresent:
			p.ReasonID = nil
			p.Comment = nil
			p.DocumentProvided = false
		case StateAbsent:
			if p.ReasonID == nil {
				return nil, fmt.Errorf("%w: для отсутствующего студента требуется причина", ErrValidation)
			}
			var isActive, requiresComment bool
			err := tx.QueryRow(ctx, `SELECT is_active, requires_comment FROM absence_reasons WHERE id = $1`, *p.ReasonID).Scan(&isActive, &requiresComment)
			if errors.Is(err, pgx.ErrNoRows) || !isActive {
				return nil, fmt.Errorf("%w: причина отсутствия не найдена или отключена", ErrValidation)
			}
			if err != nil {
				return nil, fmt.Errorf("проверка причины отсутствия: %w", err)
			}
			if requiresComment && (p.Comment == nil || strings.TrimSpace(*p.Comment) == "") {
				return nil, fmt.Errorf("%w: для выбранной причины обязателен комментарий", ErrValidation)
			}
		default:
			return nil, fmt.Errorf("%w: недопустимое состояние строки %q", ErrValidation, p.State)
		}
		out = append(out, p)
	}
	return out, nil
}

func strPtr(s string) *string {
	return &s
}

func boolStrPtr(b bool) *string {
	if b {
		return strPtr("true")
	}
	return strPtr("false")
}

func equalStrPtr(a, b *string) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}

func equalUUIDPtr(a, b *uuid.UUID) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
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

	if (status != StatusDraft && status != StatusReturned) || (authorID != actorID && actorRole != platformauth.RoleAdmin) {
		return "", ErrInvalidTransition
	}

	if err := syncUnmarkedWith(ctx, tx, reportID); err != nil {
		return "", err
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

// SyncUnmarked дописывает в редактируемый отчёт (draft/returned) студентов группы,
// появившихся после создания снимка, в состоянии unmarked (ADR 0010).
func (s *Service) SyncUnmarked(ctx context.Context, reportID uuid.UUID) error {
	return syncUnmarkedWith(ctx, s.pool, reportID)
}

// Delete безвозвратно удаляет черновик или возвращённый отчёт (доступно автору или администратору).
func (s *Service) Delete(ctx context.Context, reportID, actorID uuid.UUID, actorRole platformauth.Role) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции удаления отчёта: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var status string
	var authorID uuid.UUID
	if err := tx.QueryRow(ctx, `SELECT status, author_id FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&status, &authorID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("блокировка отчёта для удаления: %w", err)
	}

	if status != StatusDraft && status != StatusReturned {
		return ErrInvalidTransition
	}
	if authorID != actorID && actorRole != platformauth.RoleAdmin {
		return ErrForbidden
	}

	for _, q := range []string{
		`DELETE FROM change_requests WHERE report_id = $1`,
		`DELETE FROM report_history WHERE report_id = $1`,
		`DELETE FROM report_items WHERE report_id = $1`,
		`DELETE FROM reports WHERE id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, reportID); err != nil {
			return fmt.Errorf("удаление данных отчёта: %w", err)
		}
	}

	return tx.Commit(ctx)
}

type execQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func syncUnmarkedWith(ctx context.Context, db execQuerier, reportID uuid.UUID) error {
	const q = `
		INSERT INTO report_items (report_id, student_id, state)
		SELECT r.id, st.id, 'unmarked'
		FROM reports r
		JOIN report_types rt ON rt.id = r.report_type_id
		JOIN students st ON st.group_id = r.group_id
		WHERE r.id = $1
		  AND r.status IN ('draft', 'returned')
		  AND st.status = 'studying'
		  AND st.is_active = true
		  AND (rt.dormitory_only = false OR st.dormitory_id IS NOT NULL)
		  AND NOT EXISTS (
		      SELECT 1 FROM report_items ri WHERE ri.report_id = r.id AND ri.student_id = st.id
		  )
		ON CONFLICT (report_id, student_id) DO NOTHING
	`
	if _, err := db.Exec(ctx, q, reportID); err != nil {
		return fmt.Errorf("синхронизация студентов unmarked: %w", err)
	}
	return nil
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
		return authorID == actorID || role == platformauth.RoleAdmin
	case StatusAtDean:
		return platformauth.HasPermission(role, platformauth.PermReportsApproveDean)
	case StatusAtRectorate:
		return platformauth.HasPermission(role, platformauth.PermReportsApproveRectorate)
	default:
		return false
	}
}

func nextStatusOnSubmit(role platformauth.Role) string {
	if platformauth.HasPermission(role, platformauth.PermReportsApproveRectorate) {
		return StatusApproved
	}
	if platformauth.HasPermission(role, platformauth.PermReportsApproveDean) {
		return StatusAtRectorate
	}
	return StatusAtDean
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
