// Package audit ведёт неизменяемый журнал действий пользователей (проектный документ §4.9).
package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Entry struct {
	ID           uuid.UUID
	ActorID      uuid.UUID
	ActorName    string
	DeviceInfo   *string
	Action       string
	EntityType   string
	EntityID     *uuid.UUID
	OldValue     any
	NewValue     any
	OldValueText *string
	NewValueText *string
	CreatedAt    time.Time
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

// Record добавляет неизменяемую запись в audit_log.
func (s *Service) Record(ctx context.Context, actorID uuid.UUID, action, entityType string, entityID *uuid.UUID, oldVal, newVal any) error {
	return s.RecordWithDevice(ctx, actorID, nil, action, entityType, entityID, oldVal, newVal)
}

// RecordWithDevice добавляет неизменяемую запись в audit_log с информацией об устройстве.
func (s *Service) RecordWithDevice(ctx context.Context, actorID uuid.UUID, deviceInfo *string, action, entityType string, entityID *uuid.UUID, oldVal, newVal any) error {
	var oldJSON, newJSON []byte
	var err error
	if oldVal != nil {
		if oldJSON, err = json.Marshal(oldVal); err != nil {
			return fmt.Errorf("сериализация old_value аудита: %w", err)
		}
	}
	if newVal != nil {
		if newJSON, err = json.Marshal(newVal); err != nil {
			return fmt.Errorf("сериализация new_value аудита: %w", err)
		}
	}

	const q = `
		INSERT INTO audit_log (actor_id, device_info, action, entity_type, entity_id, old_value, new_value)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
	`
	if _, err := s.pool.Exec(ctx, q, actorID, deviceInfo, action, entityType, entityID, oldJSON, newJSON); err != nil {
		return fmt.Errorf("запись в журнал аудита: %w", err)
	}
	return nil
}

// List возвращает последние записи журнала аудита.
func (s *Service) List(ctx context.Context, entityType *string, limit int) ([]Entry, error) {
	return s.ListScoped(ctx, entityType, nil, limit)
}

// ListScoped возвращает последние записи журнала аудита с опциональной областью факультета.
func (s *Service) ListScoped(ctx context.Context, entityType *string, facultyID *uuid.UUID, limit int) ([]Entry, error) {
	items, _, err := s.ListScopedPaginated(ctx, entityType, facultyID, limit, 0)
	return items, err
}

// ListScopedPaginated возвращает страницу записей журнала аудита с опциональной областью факультета.
func (s *Service) ListScopedPaginated(ctx context.Context, entityType *string, facultyID *uuid.UUID, limit, offset int) ([]Entry, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT a.id, a.actor_id, u.full_name, a.device_info, a.action, a.entity_type, a.entity_id,
		       a.old_value::text, a.new_value::text, a.created_at
		FROM audit_log a
		JOIN users u ON u.id = a.actor_id
		WHERE ($1::text IS NULL OR a.entity_type = $1)
		  AND ($2::uuid IS NULL
		       OR u.faculty_id = $2
		       OR (a.entity_type = 'report' AND EXISTS (SELECT 1 FROM reports r WHERE r.id = a.entity_id AND r.faculty_id = $2))
		       OR (a.entity_type = 'study_group' AND EXISTS (SELECT 1 FROM study_groups sg WHERE sg.id = a.entity_id AND sg.faculty_id = $2))
		       OR (a.entity_type = 'student' AND EXISTS (SELECT 1 FROM students st JOIN study_groups sg ON sg.id = st.group_id WHERE st.id = a.entity_id AND sg.faculty_id = $2))
		       OR (a.entity_type = 'change_request' AND EXISTS (SELECT 1 FROM change_requests cr JOIN reports r ON r.id = cr.report_id WHERE cr.id = a.entity_id AND r.faculty_id = $2)))
		ORDER BY a.created_at DESC, a.id DESC
		LIMIT $3 OFFSET $4
	`
	rows, err := s.pool.Query(ctx, q, entityType, facultyID, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("чтение журнала аудита: %w", err)
	}
	defer rows.Close()

	var items []Entry
	for rows.Next() {
		var e Entry
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorName, &e.DeviceInfo, &e.Action, &e.EntityType, &e.EntityID, &e.OldValueText, &e.NewValueText, &e.CreatedAt); err != nil {
			return nil, false, fmt.Errorf("чтение строки аудита: %w", err)
		}
		items = append(items, e)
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
