package changerequests

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type Summary struct {
	ID              uuid.UUID
	ReportID        uuid.UUID
	AuthorID        uuid.UUID
	AuthorName      string
	TargetStage     string
	Status          string
	Reason          string
	DecisionComment *string
	ResolvedByName  *string
	ResolvedAt      *time.Time
	ChangesCount    int
	CreatedAt       time.Time
}

func (s *Service) List(ctx context.Context, status *string, limit int) ([]Summary, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	const q = `
		SELECT
			cr.id, cr.report_id, cr.author_id, au.full_name, cr.target_stage,
			cr.status, cr.reason, cr.decision_comment, ru.full_name, cr.resolved_at,
			jsonb_array_length(cr.changes_json)::int, cr.created_at
		FROM change_requests cr
		JOIN users au ON au.id = cr.author_id
		LEFT JOIN users ru ON ru.id = cr.resolved_by
		WHERE ($1::text IS NULL OR cr.status = $1)
		ORDER BY cr.created_at DESC
		LIMIT $2
	`
	rows, err := s.pool.Query(ctx, q, status, limit)
	if err != nil {
		return nil, fmt.Errorf("список запросов на изменение: %w", err)
	}
	defer rows.Close()

	var items []Summary
	for rows.Next() {
		var sm Summary
		if err := rows.Scan(
			&sm.ID, &sm.ReportID, &sm.AuthorID, &sm.AuthorName, &sm.TargetStage,
			&sm.Status, &sm.Reason, &sm.DecisionComment, &sm.ResolvedByName, &sm.ResolvedAt,
			&sm.ChangesCount, &sm.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("чтение запроса на изменение: %w", err)
		}
		items = append(items, sm)
	}
	return items, rows.Err()
}
