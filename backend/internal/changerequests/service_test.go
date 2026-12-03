package changerequests_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestChangeRequests_ValidateReasonAndOtherComment(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := changerequests.NewService(pool)

	var facID, groupID, authorID, stuID, rtID, repID, otherID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean1', 'Vice Dean', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Amanow Aman', 'ST-20', $1) RETURNING id`, groupID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report type: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'other'`).Scan(&otherID); err != nil {
		t.Fatalf("select other reason: %v", err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	if err := pool.QueryRow(ctx, `
		INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status)
		VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id
	`, rtID, groupID, facID, today, authorID).Scan(&repID); err != nil {
		t.Fatalf("insert report: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO report_items (report_id, student_id, state) VALUES ($1, $2, 'present')`, repID, stuID); err != nil {
		t.Fatalf("insert report item: %v", err)
	}

	if _, err := svc.Create(ctx, repID, authorID, "Нужно поправить", []changerequests.ItemPatch{
		{StudentID: stuID, State: "absent"},
	}); !errors.Is(err, changerequests.ErrValidation) {
		t.Fatalf("absent without reason err = %v, want ErrValidation", err)
	}

	empty := "  "
	if _, err := svc.Create(ctx, repID, authorID, "Нужно поправить", []changerequests.ItemPatch{
		{StudentID: stuID, State: "absent", ReasonID: &otherID, Comment: &empty},
	}); !errors.Is(err, changerequests.ErrValidation) {
		t.Fatalf("other without comment err = %v, want ErrValidation", err)
	}

	comment := "Справка получена позже"
	id, err := svc.Create(ctx, repID, authorID, "Уточнение причины", []changerequests.ItemPatch{
		{StudentID: stuID, State: "absent", ReasonID: &otherID, Comment: &comment, DocumentProvided: true},
	})
	if err != nil || id == uuid.Nil {
		t.Fatalf("expected valid CR creation, got id=%s err=%v", id, err)
	}
}
