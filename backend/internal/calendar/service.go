// Package calendar реализует учебный календарь: рабочие и нерабочие дни, праздники, сессии, каникулы.
package calendar

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNotFound     = errors.New("запись календаря не найдена")
	ErrInvalidRange = errors.New("дата окончания раньше даты начала")
)

type Day struct {
	Date         time.Time
	DayType      string
	IsWorkingDay bool
	Title        *string
}

type Service struct {
	pool *pgxpool.Pool
}

func NewService(pool *pgxpool.Pool) *Service {
	return &Service{pool: pool}
}

func (s *Service) ListRange(ctx context.Context, from, to time.Time) ([]Day, error) {
	if to.Before(from) {
		return nil, ErrInvalidRange
	}
	const q = `
		SELECT date, day_type, is_working_day, title
		FROM academic_calendar
		WHERE date BETWEEN $1 AND $2
		ORDER BY date
	`
	rows, err := s.pool.Query(ctx, q, from, to)
	if err != nil {
		return nil, fmt.Errorf("чтение учебного календаря: %w", err)
	}
	defer rows.Close()

	var items []Day
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Date, &d.DayType, &d.IsWorkingDay, &d.Title); err != nil {
			return nil, fmt.Errorf("чтение дня календаря: %w", err)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}

func (s *Service) UpsertDay(ctx context.Context, d Day) (Day, error) {
	const q = `
		INSERT INTO academic_calendar (date, day_type, is_working_day, title)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (date) DO UPDATE
		SET day_type = EXCLUDED.day_type,
		    is_working_day = EXCLUDED.is_working_day,
		    title = EXCLUDED.title,
		    updated_at = now()
		RETURNING date, day_type, is_working_day, title
	`
	var out Day
	err := s.pool.QueryRow(ctx, q, d.Date, d.DayType, d.IsWorkingDay, d.Title).Scan(
		&out.Date, &out.DayType, &out.IsWorkingDay, &out.Title,
	)
	if err != nil {
		return Day{}, fmt.Errorf("сохранение дня календаря: %w", err)
	}
	return out, nil
}

func (s *Service) DeleteDay(ctx context.Context, date time.Time) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM academic_calendar WHERE date = $1`, date)
	if err != nil {
		return fmt.Errorf("удаление переопределения дня календаря: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
