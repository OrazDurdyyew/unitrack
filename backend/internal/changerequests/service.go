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
func (s *Service) Create(ctx context.Context, reportID, authorID uuid.UUID, reason string, patches []ItemPatch) (uuid.UUID, error) {
	if len(strings.TrimSpace(reason)) < 3 {
		return uuid.Nil, fmt.Errorf("%w: обоснование должно быть не короче 3 символов", ErrValidation)
	}
	normalized, err := validatePatches(ctx, s.pool, patches)
	if err != nil {
		return uuid.Nil, err
	}

	var reportStatus string
	if err := s.pool.QueryRow(ctx, `SELECT status FROM reports WHERE id = $1`, reportID).Scan(&reportStatus); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrNotFound
		}
		return uuid.Nil, fmt.Errorf("поиск отчёта для запроса на изменение: %w", err)
	}

	var targetStage string
	switch reportStatus {
	case "draft", "returned":
		return uuid.Nil, ErrReportEditable
	case "at_dean":
		targetStage = "dean"
	default:
		targetStage = "rectorate"
	}

	rawJSON, err := json.Marshal(normalized)
	if err != nil {
		return uuid.Nil, fmt.Errorf("сериализация правок запроса: %w", err)
	}

	var id uuid.UUID
	err = s.pool.QueryRow(ctx, `
		INSERT INTO change_requests (report_id, author_id, target_stage, reason, changes_json)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`, reportID, authorID, targetStage, reason, rawJSON).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("создание запроса на изменение: %w", err)
	}
	return id, nil
}

// Approve атомарно применяет все правки запроса к строкам отчёта и закрывает запрос.
func (s *Service) Approve(ctx context.Context, reqID, actorID uuid.UUID, actorRole platformauth.Role) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции утверждения запроса: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var reportID uuid.UUID
	var targetStage, status string
	var rawJSON []byte
	err = tx.QueryRow(ctx, `
		SELECT report_id, target_stage, status, changes_json
		FROM change_requests
		WHERE id = $1
		FOR UPDATE
	`, reqID).Scan(&reportID, &targetStage, &status, &rawJSON)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("блокировка запроса на изменение: %w", err)
	}
	if status != "pending" {
		return ErrAlreadyResolved
	}
	if !canResolveStage(targetStage, actorRole) {
		return ErrForbidden
	}

	var patches []ItemPatch
	if err := json.Unmarshal(rawJSON, &patches); err != nil {
		return fmt.Errorf("разбор правок запроса: %w", err)
	}
	normalized, err := validatePatches(ctx, tx, patches)
	if err != nil {
		return err
	}

	for _, p := range normalized {
		if _, err := tx.Exec(ctx, `
			UPDATE report_items
			SET state = $3, reason_id = $4, comment = $5, document_provided = $6, updated_at = now()
			WHERE report_id = $1 AND student_id = $2
		`, reportID, p.StudentID, p.State, p.ReasonID, p.Comment, p.DocumentProvided); err != nil {
			return fmt.Errorf("применение правки запроса к отчёту: %w", err)
		}
	}

	if _, err := tx.Exec(ctx, `
		UPDATE change_requests
		SET status = 'approved', resolved_by = $2, resolved_at = now(), updated_at = now()
		WHERE id = $1
	`, reqID, actorID); err != nil {
		return fmt.Errorf("обновление статуса запроса на изменение: %w", err)
	}

	if _, err := tx.Exec(ctx, `
		INSERT INTO report_history (report_id, actor_id, action, diff_json)
		VALUES ($1, $2, 'change_request_approved', $3)
	`, reportID, actorID, rawJSON); err != nil {
		return fmt.Errorf("запись истории применения запроса: %w", err)
	}

	return tx.Commit(ctx)
}

// Reject отклоняет запрос с обязательным комментарием; отчёт не меняется.
func (s *Service) Reject(ctx context.Context, reqID, actorID uuid.UUID, actorRole platformauth.Role, comment string) error {
	if len(comment) < 3 {
		return ErrEmptyComment
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("начало транзакции отклонения запроса: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var targetStage, status string
	if err := tx.QueryRow(ctx, `SELECT target_stage, status FROM change_requests WHERE id = $1 FOR UPDATE`, reqID).Scan(&targetStage, &status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return fmt.Errorf("блокировка запроса на изменение: %w", err)
	}
	if status != "pending" {
		return ErrAlreadyResolved
	}
	if !canResolveStage(targetStage, actorRole) {
		return ErrForbidden
	}

	if _, err := tx.Exec(ctx, `
		UPDATE change_requests
		SET status = 'rejected', resolved_by = $2, decision_comment = $3, resolved_at = now(), updated_at = now()
		WHERE id = $1
	`, reqID, actorID, comment); err != nil {
		return fmt.Errorf("отклонение запроса на изменение: %w", err)
	}

	return tx.Commit(ctx)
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
