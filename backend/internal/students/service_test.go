package students_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func TestStudents_CRUDAtomicTransferAndScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := students.NewService(pool)

	var facID, g1, g2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&g1); err != nil {
		t.Fatalf("insert g1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-102', 2026, 'morning') RETURNING id`, facID).Scan(&g2); err != nil {
		t.Fatalf("insert g2: %v", err)
	}

	st1, err := svc.Create(ctx, students.CreateInput{
		FullName:          "Amanow Aman",
		StudentCardNumber: "ST-1",
		GroupID:           g1,
		Phone:             new("+99361000001"),
	})
	if err != nil {
		t.Fatalf("Create st1: %v", err)
	}
	st2, err := svc.Create(ctx, students.CreateInput{
		FullName:          "Berdiýew Berdi",
		StudentCardNumber: "ST-2",
		GroupID:           g2,
	})
	if err != nil {
		t.Fatalf("Create st2: %v", err)
	}

	// Конфликт при Update (занятый номер студенческого) должен откатить перевод в одной транзакции.
	dupCard := st2.StudentCardNumber
	if _, err := svc.Update(ctx, st1.ID, students.UpdateInput{
		GroupID:           &g2,
		StudentCardNumber: &dupCard,
	}); !errors.Is(err, students.ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}
	afterFail, err := svc.Get(ctx, st1.ID)
	if err != nil {
		t.Fatalf("Get after failed update: %v", err)
	}
	if afterFail.GroupID != g1 {
		t.Fatalf("expected rollback to g1, got group %s", afterFail.GroupID)
	}

	// Успешный атомарный перевод вместе с изменением ФИО.
	updated, err := svc.Update(ctx, st1.ID, students.UpdateInput{
		FullName: new("Amanow Aman II"),
		GroupID:  &g2,
	})
	if err != nil {
		t.Fatalf("Update transfer: %v", err)
	}
	if updated.GroupID != g2 || updated.FullName != "Amanow Aman II" {
		t.Fatalf("unexpected updated student: %+v", updated)
	}
	hist, err := svc.ListGroupHistory(ctx, st1.ID)
	if err != nil || len(hist) != 2 {
		t.Fatalf("expected 2 history rows, got len=%d err=%v", len(hist), err)
	}

	scoped, err := svc.ListByScope(ctx, nil, []uuid.UUID{g1}, true, 50)
	if err != nil {
		t.Fatalf("ListByScope: %v", err)
	}
	if len(scoped) != 0 {
		t.Fatalf("expected 0 students left in g1, got %d", len(scoped))
	}
}
