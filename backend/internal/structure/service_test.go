package structure_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
)

func TestStructure_FacultiesGroupsCuratorClearAndHistory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := structure.NewService(pool)

	fac, err := svc.CreateFaculty(ctx, "ECON", "Факультет экономики")
	if err != nil {
		t.Fatalf("CreateFaculty: %v", err)
	}
	updatedFac, err := svc.UpdateFaculty(ctx, fac.ID, nil, new("Факультет цифровой экономики"), nil)
	if err != nil {
		t.Fatalf("UpdateFaculty: %v", err)
	}
	if updatedFac.Name != "Факультет цифровой экономики" {
		t.Fatalf("unexpected faculty name: %s", updatedFac.Name)
	}

	_, err = svc.CreateAcademicYear(ctx, "2026/2027", 2026, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC), true)
	if err != nil {
		t.Fatalf("CreateAcademicYear: %v", err)
	}

	var curatorID = fac.ID
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, full_name, password_hash, role, faculty_id)
		VALUES ('teacher1', 'Преподаватель 1', 'hash', 'teacher', $1)
		RETURNING id
	`, fac.ID).Scan(&curatorID); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}

	g, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-101", 2025, "morning", &curatorID)
	if err != nil {
		t.Fatalf("CreateStudyGroup: %v", err)
	}
	if g.Course != 2 || g.CuratorID == nil || *g.CuratorID != curatorID {
		t.Fatalf("unexpected group after create: %+v", g)
	}

	// Переименование и снятие куратора (clearCurator = true).
	renamed, err := svc.UpdateStudyGroup(ctx, g.ID, new("YK-101-A"), nil, nil, nil, true)
	if err != nil {
		t.Fatalf("UpdateStudyGroup: %v", err)
	}
	if renamed.Name != "YK-101-A" || renamed.CuratorID != nil {
		t.Fatalf("expected renamed group with nil curator, got %+v", renamed)
	}

	var histCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM group_name_history WHERE group_id = $1`, g.ID).Scan(&histCount); err != nil {
		t.Fatalf("count group_name_history: %v", err)
	}
	if histCount != 2 {
		t.Fatalf("histCount = %d, want 2", histCount)
	}

	if _, err := svc.CreateStudyGroup(ctx, fac.ID, "YK-101-A", 2026, "morning", nil); !errors.Is(err, structure.ErrConflict) {
		t.Fatalf("expected ErrConflict for duplicate group name, got %v", err)
	}

	allowed, err := svc.ListAllowedGroupIDs(ctx, &fac.ID, nil)
	if err != nil || len(allowed) != 1 || allowed[0] != g.ID {
		t.Fatalf("unexpected ListAllowedGroupIDs: %v err=%v", allowed, err)
	}
}
