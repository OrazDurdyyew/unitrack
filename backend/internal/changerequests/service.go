// Package changerequests реализует запросы на изменение отправленных и утверждённых отчётов (§4.5).
package changerequests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

var (
	ErrNotFound        = errors.New("запрос на изменение не найден")
	ErrReportEditable  = errors.New("отчёт в черновике или возвращён — редактируйте напрямую")
	ErrForbidden       = errors.New("недостаточно прав для решения запроса на этой стадии")
	ErrAlreadyResolved = errors.New("запрос уже решён")
	ErrEmptyComment    = errors.New("комментарий при отклонении обязателен")
	ErrValidation      = errors.New("ошибка валидации запроса на изменение")
)

type ItemPatch struct {
	StudentID        uuid.UUID  `json:"student_id"`
	State            string     `json:"state"`
	ReasonID         *uuid.UUID `json:"reason_id,omitempty"`
	Comment          *string    `json:"comment,omitempty"`
	DocumentProvided bool       `json:"document_provided"`
}

type CreateResult struct {
	ID          uuid.UUID
	TargetStage string
	FacultyID   uuid.UUID
}

type ResolveResult struct {
	AuthorID uuid.UUID
	ReportID uuid.UUID
}

type diffItem struct {
	StudentID   uuid.UUID `json:"student_id"`
	StudentName string    `json:"student_name"`
	Field       string    `json:"field"`
	OldValue    *string   `json:"old_value,omitempty"`
	NewValue    *string   `json:"new_value,omitempty"`
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// GetReportID возвращает идентификатор отчёта для запроса на изменение.
func (s *Service) GetReportID(ctx context.Context, reqID uuid.UUID) (uuid.UUID, error) {
	var reportID uuid.UUID
	err := s.pool.QueryRow(ctx, `SELECT report_id FROM change_requests WHERE id = $1`, reqID).Scan(&reportID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("поиск отчёта для запроса на изменение: %w", err)
	}
	return reportID, nil
}

// Create создаёт запрос на изменение; стадия утверждающего определяется стадией отчёта (§4.5).
func (s *Service) Create(ctx context.Context, reportID, authorID uuid.UUID, reason string, patches []ItemPatch) (CreateResult, error) {
	if len(strings.TrimSpace(reason)) < 3 {
		return CreateResult{}, fmt.Errorf("%w: обоснование должно быть не короче 3 символов", ErrValidation)
	}
	normalized, err := validatePatches(ctx, s.pool, patches)
	if err != nil {
		return CreateResult{}, err
	}

	var reportStatus string
	var facultyID uuid.UUID
	if err := s.pool.QueryRow(ctx, `SELECT status, faculty_id FROM reports WHERE id = $1`, reportID).Scan(&reportStatus, &facultyID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return CreateResult{}, ErrNotFound
		}
		return CreateResult{}, fmt.Errorf("поиск отчёта для запроса на изменение: %w", err)
	}

	targetStage, err := stageForReportStatus(reportStatus)
	if err != nil {
		return CreateResult{}, err
	}

	rawJSON, err := json.Marshal(normalized)
	if err != nil {
		return CreateResult{}, fmt.Errorf("сериализация правок запроса: %w", err)
	}

	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `
		INSERT INTO change_requests (report_id, author_id, target_stage, reason, changes_json)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, reportID, authorID, targetStage, reason, rawJSON).Scan(&id)
	if err != nil {
		return CreateResult{}, fmt.Errorf("создание запроса на изменение: %w", err)
	}
	return CreateResult{ID: id, TargetStage: targetStage, FacultyID: facultyID}, nil
}

// Approve атомарно применяет все правки запроса к строкам отчёта, перепроверяя стадию по текущему статусу отчёта.
func (s *Service) Approve(ctx context.Context, reqID, actorID uuid.UUID, actorRole platformauth.Role) (ResolveResult, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResolveResult{}, fmt.Errorf("начало транзакции утверждения запроса: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reportID, authorID uuid.UUID
	var status string
	var rawJSON []byte
	err = tx.QueryRow(ctx, `
		SELECT report_id, author_id, status, changes_json
		FROM change_requests
		WHERE id = $1
		FOR UPDATE
	`, reqID).Scan(&reportID, &authorID, &status, &rawJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return ResolveResult{}, ErrNotFound
	}
	if err != nil {
		return ResolveResult{}, fmt.Errorf("блокировка запроса на изменение: %w", err)
	}
	if status != "pending" {
		return ResolveResult{}, ErrAlreadyResolved
	}

	var reportStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&reportStatus); err != nil {
		return ResolveResult{}, fmt.Errorf("блокировка отчёта для утверждения запроса: %w", err)
	}
	currentStage, err := stageForReportStatus(reportStatus)
	if err != nil {
		return ResolveResult{}, err
	}
	if !canResolveStage(currentStage, actorRole) {
		return ResolveResult{}, ErrForbidden
	}

	var patches []ItemPatch
	if err := json.Unmarshal(rawJSON, &patches); err != nil {
		return ResolveResult{}, fmt.Errorf("разбор правок запроса: %w", err)
	}
	normalized, err := validatePatches(ctx, tx, patches)
	if err != nil {
		return ResolveResult{}, err
	}

	var diffs []diffItem
	for _, p := range normalized {
		var studentName, oldState string
		var oldReasonID *uuid.UUID
		var oldReasonName, oldComment *string
		var oldDoc bool
		itemErr := tx.QueryRow(ctx, `
			SELECT st.full_name, ri.state, ri.reason_id, ar.name, ri.comment, ri.document_provided
			FROM report_items ri
			JOIN students st ON st.id = ri.student_id
			LEFT JOIN absence_reasons ar ON ar.id = ri.reason_id
			WHERE ri.report_id = $1 AND ri.student_id = $2
			FOR UPDATE OF ri
		`, reportID, p.StudentID).Scan(&studentName, &oldState, &oldReasonID, &oldReasonName, &oldComment, &oldDoc)
		if itemErr == nil {
			var newReasonName *string
			if p.ReasonID != nil {
				var rn string
				if qErr := tx.QueryRow(ctx, `SELECT name FROM absence_reasons WHERE id = $1`, *p.ReasonID).Scan(&rn); qErr == nil {
					newReasonName = &rn
				}
			}
			if oldState != p.State {
				diffs = append(diffs, diffItem{StudentID: p.StudentID, StudentName: studentName, Field: "state", OldValue: strPtr(oldState), NewValue: strPtr(p.State)})
			}
			if !equalUUIDPtr(oldReasonID, p.ReasonID) {
				diffs = append(diffs, diffItem{StudentID: p.StudentID, StudentName: studentName, Field: "reason", OldValue: oldReasonName, NewValue: newReasonName})
			}
			if !equalStrPtr(oldComment, p.Comment) {
				diffs = append(diffs, diffItem{StudentID: p.StudentID, StudentName: studentName, Field: "comment", OldValue: oldComment, NewValue: p.Comment})
			}
			if oldDoc != p.DocumentProvided {
				diffs = append(diffs, diffItem{StudentID: p.StudentID, StudentName: studentName, Field: "document_provided", OldValue: boolStrPtr(oldDoc), NewValue: boolStrPtr(p.DocumentProvided)})
			}
		} else if !errors.Is(itemErr, pgx.ErrNoRows) {
			return ResolveResult{}, fmt.Errorf("чтение строки отчёта для запроса: %w", itemErr)
		}

		if _, err := tx.Exec(ctx, `
			UPDATE report_items
			SET state = $3, reason_id = $4, comment = $5, document_provided = $6, updated_at = now()
			WHERE report_id = $1 AND student_id = $2
		`, reportID, p.StudentID, p.State, p.ReasonID, p.Comment, p.DocumentProvided); err != nil {
			return ResolveResult{}, fmt.Errorf("применение правки запроса к отчёту: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE change_requests
		SET status = 'approved', target_stage = $2, resolved_by = $3, resolved_at = now(), updated_at = now()
		WHERE id = $1
	`, reqID, currentStage, actorID); err != nil {
		return ResolveResult{}, fmt.Errorf("обновление статуса запроса на изменение: %w", err)
	}

	diffJSON := rawJSON
	if len(diffs) > 0 {
		if encoded, mErr := json.Marshal(diffs); mErr == nil {
			diffJSON = encoded
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action, diff_json)
		VALUES ($1, $2, 'change_request_approved', $3)
	`, reportID, actorID, diffJSON); err != nil {
		return ResolveResult{}, fmt.Errorf("запись истории применения запроса: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ResolveResult{}, err
	}
	return ResolveResult{AuthorID: authorID, ReportID: reportID}, nil
}

// Reject отклоняет запрос с обязательным комментарием, перепроверяя стадию по текущему статусу отчёта; отчёт не меняется.
func (s *Service) Reject(ctx context.Context, reqID, actorID uuid.UUID, actorRole platformauth.Role, comment string) (ResolveResult, error) {
	if len(strings.TrimSpace(comment)) < 3 {
		return ResolveResult{}, ErrEmptyComment
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ResolveResult{}, fmt.Errorf("начало транзакции отклонения запроса: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reportID, authorID uuid.UUID
	var status string
	if err := tx.QueryRow(ctx, `SELECT report_id, author_id, status FROM change_requests WHERE id = $1 FOR UPDATE`, reqID).Scan(&reportID, &authorID, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ResolveResult{}, ErrNotFound
		}
		return ResolveResult{}, fmt.Errorf("блокировка запроса на изменение: %w", err)
	}
	if status != "pending" {
		return ResolveResult{}, ErrAlreadyResolved
	}

	var reportStatus string
	if err := tx.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1 FOR UPDATE`, reportID).Scan(&reportStatus); err != nil {
		return ResolveResult{}, fmt.Errorf("блокировка отчёта для отклонения запроса: %w", err)
	}
	currentStage, err := stageForReportStatus(reportStatus)
	if err != nil {
		return ResolveResult{}, err
	}
	if !canResolveStage(currentStage, actorRole) {
		return ResolveResult{}, ErrForbidden
	}

	if _, err := tx.Exec(ctx, `
		UPDATE change_requests
		SET status = 'rejected', target_stage = $2, resolved_by = $3, decision_comment = $4, resolved_at = now(), updated_at = now()
		WHERE id = $1
	`, reqID, currentStage, actorID, comment); err != nil {
		return ResolveResult{}, fmt.Errorf("отклонение запроса на изменение: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return ResolveResult{}, err
	}
	return ResolveResult{AuthorID: authorID, ReportID: reportID}, nil
}

func stageForReportStatus(reportStatus string) (string, error) {
	switch reportStatus {
	case "draft", "returned":
		return "", ErrReportEditable
	case "at_dean":
		return "dean", nil
	default:
		return "rectorate", nil
	}
}

func strPtr(s string) *string { return &s }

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

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func validatePatches(ctx context.Context, q rowQuerier, patches []ItemPatch) ([]ItemPatch, error) {
	if len(patches) == 0 {
		return nil, fmt.Errorf("%w: список правок пуст", ErrValidation)
	}
	out := make([]ItemPatch, 0, len(patches))
	for _, p := range patches {
		switch p.State {
		case "present":
			p.ReasonID = nil
			p.Comment = nil
			p.DocumentProvided = false
		case "absent":
			if p.ReasonID == nil {
				return nil, fmt.Errorf("%w: для отсутствующего студента требуется причина", ErrValidation)
			}
			var isActive, requiresComment bool
			err := q.QueryRow(ctx, `SELECT is_active, requires_comment FROM absence_reasons WHERE id = $1`, *p.ReasonID).Scan(&isActive, &requiresComment)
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

func canResolveStage(targetStage string, role platformauth.Role) bool {
	switch targetStage {
	case "dean":
		return platformauth.HasPermission(role, platformauth.PermChangeRequestsDean)
	case "rectorate":
		return platformauth.HasPermission(role, platformauth.PermChangeRequestsRectorate)
	default:
		return false
	}
}
