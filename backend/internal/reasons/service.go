// Package reasons реализует справочник причин отсутствия студентов (проектный документ §4.4).
package reasons

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound = errors.New("причина отсутствия не найдена")
	ErrConflict = errors.New("причина с таким кодом уже существует")
	ErrInUse    = errors.New("причина используется в отчётах")
)

type AbsenceReason struct {
	ID               uuid.UUID
	Code             string
	Name             string
	RequiresDocument bool
	RequiresComment  bool
	CountsAsAbsence  bool
	IsActive         bool
	SortOrder        int
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) List(ctx context.Context, includeInactive bool) ([]AbsenceReason, error) {
	const q = `
		SELECT id, code, name, requires_document, requires_comment, counts_as_absence, is_active, sort_order
		FROM absence_reasons
		WHERE ($1 OR is_active = true)
		ORDER BY sort_order, name
	`
	rows, err := s.pool.Query(ctx, q, includeInactive)
	if err != nil {
		return nil, fmt.Errorf("список причин отсутствия: %w", err)
	}
	defer rows.Close()

	var items []AbsenceReason
	for rows.Next() {
		var r AbsenceReason
		if err := rows.Scan(
			&r.ID, &r.Code, &r.Name, &r.RequiresDocument,
			&r.RequiresComment, &r.CountsAsAbsence, &r.IsActive, &r.SortOrder,
		); err != nil {
			return nil, fmt.Errorf("чтение причины отсутствия: %w", err)
		}
		items = append(items, r)
	}
	return items, rows.Err()
}

func (s *Service) Create(ctx context.Context, r AbsenceReason) (AbsenceReason, error) {
	const q = `
		INSERT INTO absence_reasons (code, name, requires_document, requires_comment, counts_as_absence, sort_order)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, code, name, requires_document, requires_comment, counts_as_absence, is_active, sort_order
	`
	var out AbsenceReason
	err := s.pool.QueryRow(ctx, q,
		r.Code, r.Name, r.RequiresDocument, r.RequiresComment, r.CountsAsAbsence, r.SortOrder,
	).Scan(
		&out.ID, &out.Code, &out.Name, &out.RequiresDocument,
		&out.RequiresComment, &out.CountsAsAbsence, &out.IsActive, &out.SortOrder,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return AbsenceReason{}, ErrConflict
		}
		return AbsenceReason{}, fmt.Errorf("создание причины отсутствия: %w", err)
	}
	return out, nil
}

func (s *Service) Update(
	ctx context.Context,
	id uuid.UUID,
	name *string,
	requiresDocument, requiresComment, countsAsAbsence, isActive *bool,
	sortOrder *int,
) (AbsenceReason, error) {
	const q = `
		UPDATE absence_reasons
		SET name = COALESCE($2, name),
		    requires_document = COALESCE($3, requires_document),
		    requires_comment = COALESCE($4, requires_comment),
		    counts_as_absence = COALESCE($5, counts_as_absence),
		    is_active = COALESCE($6, is_active),
		    sort_order = COALESCE($7, sort_order),
		    updated_at = now()
		WHERE id = $1
		RETURNING id, code, name, requires_document, requires_comment, counts_as_absence, is_active, sort_order
	`
	var out AbsenceReason
	err := s.pool.QueryRow(ctx, q,
		id, name, requiresDocument, requiresComment, countsAsAbsence, isActive, sortOrder,
	).Scan(
		&out.ID, &out.Code, &out.Name, &out.RequiresDocument,
		&out.RequiresComment, &out.CountsAsAbsence, &out.IsActive, &out.SortOrder,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return AbsenceReason{}, ErrNotFound
	}
	if err != nil {
		return AbsenceReason{}, fmt.Errorf("обновление причины отсутствия: %w", err)
	}
	return out, nil
}

// Delete безвозвратно удаляет причину отсутствия, если она не используется в отчётах.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM absence_reasons WHERE id = $1`, id)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23503" {
			return ErrInUse
		}
		return fmt.Errorf("удаление причины отсутствия: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
