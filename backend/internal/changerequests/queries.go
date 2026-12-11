package changerequests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type ChangeDetail struct {
	StudentID        uuid.UUID
	StudentName      string
	State            string
	ReasonID         *uuid.UUID
	ReasonName       *string
	Comment          *string
	DocumentProvided bool
}

type Summary struct {
	ID              uuid.UUID
	ReportID        uuid.UUID
	FacultyID       uuid.UUID
	AuthorID        uuid.UUID
	AuthorName      string
	TargetStage     string
	Status          string
	Reason          string
	DecisionComment *string
	ResolvedByName  *string
	ResolvedAt      *time.Time
	ChangesCount    int
	Changes         []ChangeDetail
	CreatedAt       time.Time
}

type ListFilter struct {
	Status    *string
	ReportID  *uuid.UUID
	AuthorID  *uuid.UUID
	FacultyID *uuid.UUID
	Limit     int
	Offset    int
}

func (s *Service) List(ctx context.Context, status *string, limit int) ([]Summary, error) {
	return s.ListFiltered(ctx, ListFilter{Status: status, Limit: limit})
}

func (s *Service) ListFiltered(ctx context.Context, f ListFilter) ([]Summary, error) {
	items, _, err := s.ListFilteredPaginated(ctx, f)
	return items, err
}

// ListFilteredPaginated возвращает страницу запросов на изменение с признаком наличия следующей страницы.
func (s *Service) ListFilteredPaginated(ctx context.Context, f ListFilter) ([]Summary, bool, error) {
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}
	const q = `
		SELECT
			cr.id, cr.report_id, r.faculty_id, cr.author_id, au.full_name, cr.target_stage,
			cr.status, cr.reason, cr.decision_comment, ru.full_name, cr.resolved_at,
			jsonb_array_length(cr.changes_json)::int, cr.changes_json, cr.created_at
		FROM change_requests cr
		JOIN reports r ON r.id = cr.report_id
		JOIN users au ON au.id = cr.author_id
		LEFT JOIN users ru ON ru.id = cr.resolved_by
		WHERE ($1::text IS NULL OR cr.status = $1)
		  AND ($2::uuid IS NULL OR cr.report_id = $2)
		  AND ($3::uuid IS NULL OR cr.author_id = $3)
		  AND ($4::uuid IS NULL OR r.faculty_id = $4)
		ORDER BY cr.created_at DESC, cr.id DESC
		LIMIT $5 OFFSET $6
	`
	rows, err := s.pool.Query(ctx, q, f.Status, f.ReportID, f.AuthorID, f.FacultyID, limit+1, offset)
	if err != nil {
		return nil, false, fmt.Errorf("список запросов на изменение: %w", err)
	}
	defer rows.Close()

	var items []Summary
	var rawPatches [][]ItemPatch
	for rows.Next() {
		var sm Summary
		var raw []byte
		if err := rows.Scan(
			&sm.ID, &sm.ReportID, &sm.FacultyID, &sm.AuthorID, &sm.AuthorName, &sm.TargetStage,
			&sm.Status, &sm.Reason, &sm.DecisionComment, &sm.ResolvedByName, &sm.ResolvedAt,
			&sm.ChangesCount, &raw, &sm.CreatedAt,
		); err != nil {
			return nil, false, fmt.Errorf("чтение запроса на изменение: %w", err)
		}
		var patches []ItemPatch
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &patches) // повреждённый JSON трактуется как пустой список
		}
		rawPatches = append(rawPatches, patches)
		items = append(items, sm)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
		rawPatches = rawPatches[:limit]
	}
	if err := s.hydrateChanges(ctx, items, rawPatches); err != nil {
		return nil, false, err
	}
	return items, hasMore, nil
}

func (s *Service) GetSummary(ctx context.Context, id uuid.UUID) (Summary, error) {
	const q = `
		SELECT
			cr.id, cr.report_id, r.faculty_id, cr.author_id, au.full_name, cr.target_stage,
			cr.status, cr.reason, cr.decision_comment, ru.full_name, cr.resolved_at,
			jsonb_array_length(cr.changes_json)::int, cr.changes_json, cr.created_at
		FROM change_requests cr
		JOIN reports r ON r.id = cr.report_id
		JOIN users au ON au.id = cr.author_id
		LEFT JOIN users ru ON ru.id = cr.resolved_by
		WHERE cr.id = $1
	`
	var sm Summary
	var raw []byte
	err := s.pool.QueryRow(ctx, q, id).Scan(
		&sm.ID, &sm.ReportID, &sm.FacultyID, &sm.AuthorID, &sm.AuthorName, &sm.TargetStage,
		&sm.Status, &sm.Reason, &sm.DecisionComment, &sm.ResolvedByName, &sm.ResolvedAt,
		&sm.ChangesCount, &raw, &sm.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return Summary{}, ErrNotFound
	}
	if err != nil {
		return Summary{}, fmt.Errorf("чтение запроса на изменение: %w", err)
	}
	var patches []ItemPatch
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &patches)
	}
	items := []Summary{sm}
	if err := s.hydrateChanges(ctx, items, [][]ItemPatch{patches}); err != nil {
		return Summary{}, err
	}
	return items[0], nil
}

func (s *Service) hydrateChanges(ctx context.Context, items []Summary, rawPatches [][]ItemPatch) error {
	if len(items) == 0 {
		return nil
	}
	stuSet := map[uuid.UUID]struct{}{}
	reasonSet := map[uuid.UUID]struct{}{}
	for _, list := range rawPatches {
		for _, p := range list {
			stuSet[p.StudentID] = struct{}{}
			if p.ReasonID != nil {
				reasonSet[*p.ReasonID] = struct{}{}
			}
		}
	}

	stuNames := make(map[uuid.UUID]string, len(stuSet))
	if len(stuSet) > 0 {
		ids := make([]uuid.UUID, 0, len(stuSet))
		for id := range stuSet {
			ids = append(ids, id)
		}
		rows, err := s.pool.Query(ctx, `SELECT id, full_name FROM students WHERE id = ANY($1)`, ids)
		if err != nil {
			return fmt.Errorf("чтение студентов для запросов: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			stuNames[id] = name
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	reasonNames := make(map[uuid.UUID]string, len(reasonSet))
	if len(reasonSet) > 0 {
		ids := make([]uuid.UUID, 0, len(reasonSet))
		for id := range reasonSet {
			ids = append(ids, id)
		}
		rows, err := s.pool.Query(ctx, `SELECT id, name FROM absence_reasons WHERE id = ANY($1)`, ids)
		if err != nil {
			return fmt.Errorf("чтение причин для запросов: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			reasonNames[id] = name
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}

	for i := range items {
		patches := rawPatches[i]
		details := make([]ChangeDetail, 0, len(patches))
		for _, p := range patches {
			var rName *string
			if p.ReasonID != nil {
				if name, ok := reasonNames[*p.ReasonID]; ok {
					n := name
					rName = &n
				}
			}
			details = append(details, ChangeDetail{
				StudentID:        p.StudentID,
				StudentName:      stuNames[p.StudentID],
				State:            p.State,
				ReasonID:         p.ReasonID,
				ReasonName:       rName,
				Comment:          p.Comment,
				DocumentProvided: p.DocumentProvided,
			})
		}
		items[i].Changes = details
	}
	return nil
}
