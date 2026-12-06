// Package notifications реализует внутренние уведомления без внешних push-сервисов (§4.8).
package notifications

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Notification struct {
	ID         uuid.UUID
	UserID     uuid.UUID
	EventType  string
	Title      string
	Body       string
	EntityType *string
	EntityID   *uuid.UUID
	IsRead     bool
	CreatedAt  time.Time
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) Create(ctx context.Context, userID uuid.UUID, eventType, title, body string, entityType *string, entityID *uuid.UUID) error {
	const q = `
		INSERT INTO notifications (user_id, event_type, title, body, entity_type, entity_id)
		VALUES ($1, $2, $3, $4, $5, $6)
	`
	if _, err := s.pool.Exec(ctx, q, userID, eventType, title, body, entityType, entityID); err != nil {
		return fmt.Errorf("создание уведомления: %w", err)
	}
	return nil
}

func (s *Service) ListForUser(ctx context.Context, userID uuid.UUID, unreadOnly bool, limit int) ([]Notification, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT id, user_id, event_type, title, body, entity_type, entity_id, is_read, created_at
		FROM notifications
		WHERE user_id = $1 AND ($2 = false OR is_read = false)
		ORDER BY created_at DESC
		LIMIT $3
	`
	rows, err := s.pool.Query(ctx, q, userID, unreadOnly, limit)
	if err != nil {
		return nil, 0, fmt.Errorf("список уведомлений: %w", err)
	}
	defer rows.Close()

	var items []Notification
	for rows.Next() {
		var n Notification
		if err := rows.Scan(&n.ID, &n.UserID, &n.EventType, &n.Title, &n.Body, &n.EntityType, &n.EntityID, &n.IsRead, &n.CreatedAt); err != nil {
			return nil, 0, fmt.Errorf("чтение уведомления: %w", err)
		}
		items = append(items, n)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	var unread int
	if err := s.pool.QueryRow(ctx, `SELECT count(*) FROM notifications WHERE user_id = $1 AND is_read = false`, userID).Scan(&unread); err != nil {
		return nil, 0, fmt.Errorf("подсчёт непрочитанных уведомлений: %w", err)
	}
	return items, unread, nil
}

func (s *Service) MarkRead(ctx context.Context, userID, notificationID uuid.UUID) error {
	if _, err := s.pool.Exec(ctx, `UPDATE notifications SET is_read = true WHERE id = $1 AND user_id = $2`, notificationID, userID); err != nil {
		return fmt.Errorf("отметка уведомления прочитанным: %w", err)
	}
	return nil
}

func (s *Service) MarkAllRead(ctx context.Context, userID uuid.UUID) error {
	if _, err := s.pool.Exec(ctx, `UPDATE notifications SET is_read = true WHERE user_id = $1 AND is_read = false`, userID); err != nil {
		return fmt.Errorf("отметка всех уведомлений прочитанными: %w", err)
	}
	return nil
}

// NotifyRoles отправляет уведомление всем активным пользователям с указанными ролями (и факультетом, если задан).
func (s *Service) NotifyRoles(ctx context.Context, roles []string, facultyID *uuid.UUID, eventType, title, body string, entityType *string, entityID *uuid.UUID) error {
	const q = `
		INSERT INTO notifications (user_id, event_type, title, body, entity_type, entity_id)
		SELECT id, $3, $4, $5, $6, $7
		FROM users
		WHERE is_active = true
		  AND role = ANY($1)
		  AND ($2::uuid IS NULL OR faculty_id = $2)
	`
	if _, err := s.pool.Exec(ctx, q, roles, facultyID, eventType, title, body, entityType, entityID); err != nil {
		return fmt.Errorf("рассылка уведомлений ролям: %w", err)
	}
	return nil
}

// RunScheduledMaintenance рассылает напоминания через 3 и 7 дней по нерешённым запросам (§4.2, §4.8)
// и очищает устаревшие ключи идемпотентности старше 7 дней.
func (s *Service) RunScheduledMaintenance(ctx context.Context) error {
	type pendingCR struct {
		ID          uuid.UUID
		TargetStage string
		FacultyID   uuid.UUID
		IsSevenDays bool
	}

	const q = `
		SELECT cr.id, cr.target_stage, r.faculty_id,
		       (cr.created_at <= now() - interval '7 days' AND cr.reminded_7d_at IS NULL) AS is_7d
		FROM change_requests cr
		JOIN reports r ON r.id = cr.report_id
		WHERE cr.status = 'pending'
		  AND (
		      (cr.created_at <= now() - interval '3 days' AND cr.reminded_3d_at IS NULL)
		      OR (cr.created_at <= now() - interval '7 days' AND cr.reminded_7d_at IS NULL)
		  )
	`
	rows, err := s.pool.Query(ctx, q)
	if err != nil {
		return fmt.Errorf("поиск просроченных запросов на изменение: %w", err)
	}
	var pending []pendingCR
	for rows.Next() {
		var p pendingCR
		if err := rows.Scan(&p.ID, &p.TargetStage, &p.FacultyID, &p.IsSevenDays); err != nil {
			rows.Close()
			return fmt.Errorf("чтение запроса для напоминания: %w", err)
		}
		pending = append(pending, p)
	}
	rows.Close()

	entityType := "change_request"
	for _, p := range pending {
		roles := []string{"rector", "prorector", "rectorate_staff", "admin"}
		var fid *uuid.UUID
		if p.TargetStage == "dean" {
			roles = []string{"dean"}
			fid = &p.FacultyID
		}
		days := "3"
		updateSQL := `UPDATE change_requests SET reminded_3d_at = now() WHERE id = $1`
		if p.IsSevenDays {
			days = "7"
			updateSQL = `UPDATE change_requests SET reminded_7d_at = now(), reminded_3d_at = COALESCE(reminded_3d_at, now()) WHERE id = $1`
		}
		if err := s.NotifyRoles(
			ctx,
			roles,
			fid,
			"change_request_reminder",
			"Напоминание о запросе на изменение",
			fmt.Sprintf("Запрос ожидает рассмотрения более %s дней", days),
			&entityType,
			&p.ID,
		); err != nil {
			return fmt.Errorf("отправка напоминания по запросу: %w", err)
		}
		if _, err := s.pool.Exec(ctx, updateSQL, p.ID); err != nil {
			return fmt.Errorf("обновление отметки напоминания: %w", err)
		}
	}

	_, _ = s.pool.Exec(ctx, `DELETE FROM idempotency_keys WHERE created_at < now() - interval '7 days'`)
	_, _ = s.pool.Exec(ctx, `
		DELETE FROM refresh_tokens
		WHERE expires_at < now() - interval '7 days'
		   OR (revoked_at IS NOT NULL AND revoked_at < now() - interval '7 days')
	`)
	return nil
}
