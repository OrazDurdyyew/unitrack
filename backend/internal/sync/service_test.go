package sync_test

import (
	"context"
	"testing"
	"time"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	syncpkg "github.com/OrazDurdyyew/unitrack/backend/internal/sync"
)

func TestSync_FullDeltaAndScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	stSvc := structure.NewService(pool)
	svc := syncpkg.NewService(pool)

	facA, err := stSvc.CreateFaculty(ctx, "SYN_A", "Sync Fac A")
	if err != nil {
		t.Fatalf("CreateFaculty A: %v", err)
	}
	facB, err := stSvc.CreateFaculty(ctx, "SYN_B", "Sync Fac B")
	if err != nil {
		t.Fatalf("CreateFaculty B: %v", err)
	}
	grpA, err := stSvc.CreateStudyGroup(ctx, facA.ID, "SA-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("CreateStudyGroup A: %v", err)
	}
	grpB, err := stSvc.CreateStudyGroup(ctx, facB.ID, "SB-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("CreateStudyGroup B: %v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Студент A', 'S-1', $1)`, grpA.ID); err != nil {
		t.Fatalf("insert stuA: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Студент B', 'S-2', $1)`, grpB.ID); err != nil {
		t.Fatalf("insert stuB: %v", err)
	}

	// Полный снимок с областью своего факультета (facA).
	fullRes, err := svc.Changes(ctx, syncpkg.ChangesInput{
		Scope:     platformauth.ScopeFaculty,
		FacultyID: &facA.ID,
	})
	if err != nil {
		t.Fatalf("Changes full: %v", err)
	}
	if !fullRes.FullSync {
		t.Fatalf("expected FullSync=true")
	}
	if len(fullRes.Faculties) != 1 || fullRes.Faculties[0].ID != facA.ID {
		t.Fatalf("expected only facA, got %+v", fullRes.Faculties)
	}
	if len(fullRes.Students) != 1 || fullRes.Students[0].StudentCardNumber != "S-1" {
		t.Fatalf("expected only stuA, got %+v", fullRes.Students)
	}
	if len(fullRes.AbsenceReasons) == 0 || len(fullRes.ReportTypes) == 0 {
		t.Fatalf("expected seeded reasons & report types in full sync")
	}

	cursor := fullRes.ServerTime
	time.Sleep(15 * time.Millisecond)

	// Добавляем ещё одного студента в facA после cursor.
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Студент A2', 'S-3', $1)`, grpA.ID); err != nil {
		t.Fatalf("insert stuA2: %v", err)
	}

	deltaRes, err := svc.Changes(ctx, syncpkg.ChangesInput{
		UpdatedSince: &cursor,
		Scope:        platformauth.ScopeFaculty,
		FacultyID:    &facA.ID,
	})
	if err != nil {
		t.Fatalf("Changes delta: %v", err)
	}
	if deltaRes.FullSync {
		t.Fatalf("expected FullSync=false for delta")
	}
	if len(deltaRes.Students) != 1 || deltaRes.Students[0].StudentCardNumber != "S-3" {
		t.Fatalf("expected only newly inserted student S-3 in delta, got %+v", deltaRes.Students)
	}
	if len(deltaRes.Faculties) != 0 || len(deltaRes.AbsenceReasons) != 0 {
		t.Fatalf("expected unchanged faculties/reasons to be empty in delta")
	}
}
