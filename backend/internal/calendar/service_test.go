package calendar_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OrazDurdyyew/unitrack/backend/internal/calendar"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestCalendar_UpsertListAndDelete(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := calendar.NewService(pool)

	d1 := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	title1 := "День нейтралитета"

	// Invalid range must return ErrInvalidRange.
	if _, err := svc.ListRange(ctx, d2, d1); !errors.Is(err, calendar.ErrInvalidRange) {
		t.Fatalf("expected ErrInvalidRange, got %v", err)
	}

	created, err := svc.UpsertDay(ctx, calendar.Day{
		Date:         d1,
		DayType:      "holiday",
		IsWorkingDay: false,
		Title:        &title1,
	})
	if err != nil {
		t.Fatalf("UpsertDay insert: %v", err)
	}
	if created.DayType != "holiday" || created.IsWorkingDay || created.Title == nil || *created.Title != title1 {
		t.Fatalf("unexpected created day: %+v", created)
	}

	// Second UpsertDay on same date must overwrite fields.
	title2 := "Перенос рабочего дня"
	updated, err := svc.UpsertDay(ctx, calendar.Day{
		Date:         d1,
		DayType:      "working",
		IsWorkingDay: true,
		Title:        &title2,
	})
	if err != nil {
		t.Fatalf("UpsertDay update: %v", err)
	}
	if updated.DayType != "working" || !updated.IsWorkingDay || updated.Title == nil || *updated.Title != title2 {
		t.Fatalf("unexpected updated day: %+v", updated)
	}

	if _, err := svc.UpsertDay(ctx, calendar.Day{
		Date:         d2,
		DayType:      "session",
		IsWorkingDay: true,
		Title:        nil,
	}); err != nil {
		t.Fatalf("UpsertDay d2: %v", err)
	}

	items, err := svc.ListRange(ctx, d1, d2)
	if err != nil {
		t.Fatalf("ListRange: %v", err)
	}
	if len(items) != 2 || !items[0].Date.Equal(d1) || !items[1].Date.Equal(d2) {
		t.Fatalf("expected 2 sorted days, got %+v", items)
	}

	if err := svc.DeleteDay(ctx, d1); err != nil {
		t.Fatalf("DeleteDay: %v", err)
	}
	if err := svc.DeleteDay(ctx, d1); !errors.Is(err, calendar.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
}
