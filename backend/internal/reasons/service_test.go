package reasons_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
)

func TestReasons_ListCreateUpdateAndConflict(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := reasons.NewService(pool)

	initial, err := svc.List(ctx, false)
	if err != nil || len(initial) == 0 {
		t.Fatalf("List initial seeded reasons: len=%d err=%v", len(initial), err)
	}

	created, err := svc.Create(ctx, reasons.AbsenceReason{
		Code:             "olympiad",
		Name:             "Олимпиада",
		RequiresDocument: true,
		RequiresComment:  true,
		CountsAsAbsence:  false,
		SortOrder:        55,
	})
	if err != nil {
		t.Fatalf("Create reason: %v", err)
	}
	if !created.IsActive || created.CountsAsAbsence || !created.RequiresDocument {
		t.Fatalf("unexpected created reason: %+v", created)
	}

	if _, err := svc.Create(ctx, reasons.AbsenceReason{
		Code:      "olympiad",
		Name:      "Дубликат",
		SortOrder: 56,
	}); !errors.Is(err, reasons.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate code, got %v", err)
	}

	updated, err := svc.Update(ctx, created.ID, new("Республиканская олимпиада"), nil, nil, nil, new(false), new(60))
	if err != nil {
		t.Fatalf("Update reason: %v", err)
	}
	if updated.Name != "Республиканская олимпиада" || updated.IsActive || updated.SortOrder != 60 {
		t.Fatalf("unexpected updated reason: %+v", updated)
	}

	if _, err := svc.Update(ctx, uuid.New(), new("Missing"), nil, nil, nil, nil, nil); !errors.Is(err, reasons.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown reason id, got %v", err)
	}

	activeOnly, err := svc.List(ctx, false)
	if err != nil {
		t.Fatalf("List active: %v", err)
	}
	withInactive, err := svc.List(ctx, true)
	if err != nil {
		t.Fatalf("List with inactive: %v", err)
	}
	if len(withInactive) != len(activeOnly)+1 {
		t.Fatalf("expected 1 inactive reason difference: active=%d all=%d", len(activeOnly), len(withInactive))
	}

	if err := svc.Delete(ctx, created.ID); err != nil {
		t.Fatalf("Delete reason: %v", err)
	}
	if err := svc.Delete(ctx, created.ID); !errors.Is(err, reasons.ErrNotFound) {
		t.Fatalf("expected ErrNotFound on second delete, got %v", err)
	}
	afterDelete, err := svc.List(ctx, true)
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(afterDelete) != len(activeOnly) {
		t.Fatalf("expected count %d after delete, got %d", len(activeOnly), len(afterDelete))
	}
}
