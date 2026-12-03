package analytics_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestAnalytics_TodayPreliminaryAndRiskCountsAsAbsence(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := analytics.NewService(pool)

	var facID, grpID, authorID, stuID, rtID, unexcusedID, lateID, rep1, rep2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'YK-101', 2026, 'morning') RETURNING id`, facID).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean', 'Vice Dean', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Amanow Aman', 'R-1', $1) RETURNING id`, grpID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report_type: %v", err)
	}
	// family -> counts_as_absence = true; late -> counts_as_absence = false.
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'family'`).Scan(&unexcusedID); err != nil {
		t.Fatalf("select family reason: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'late'`).Scan(&lateID); err != nil {
		t.Fatalf("select late reason: %v", err)
	}

	d1 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)

	// Отчёт за d1 ещё в at_dean -> is_preliminary = true, в риск-студентах НЕ учитывается!
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status) VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id`, rtID, grpID, facID, d1, authorID).Scan(&rep1); err != nil {
		t.Fatalf("insert rep1: %v", err)
	}
	// Отчёт за d2 утверждён (approved), но там только опоздание (late, counts_as_absence=false).
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status) VALUES ($1, $2, $3, $4, 'morning', $5, 'approved') RETURNING id`, rtID, grpID, facID, d2, authorID).Scan(&rep2); err != nil {
		t.Fatalf("insert rep2: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO report_items (report_id, student_id, state, reason_id)
		VALUES ($1, $2, 'absent', $3), ($4, $2, 'absent', $5)
	`, rep1, stuID, unexcusedID, rep2, lateID); err != nil {
		t.Fatalf("insert report_items: %v", err)
	}

	todayD1, err := svc.Today(ctx, d1, &facID)
	if err != nil {
		t.Fatalf("Today d1: %v", err)
	}
	if !todayD1.IsPreliminary || todayD1.AbsentCount != 1 {
		t.Fatalf("expected preliminary=true absent=1 on d1, got %+v", todayD1)
	}

	// Порог min_absences = 1: опоздание (counts_as_absence=false) и неутверждённый rep1 не дают риска!
	riskBefore, err := svc.RiskStudents(ctx, d1, d2, 1, &facID)
	if err != nil {
		t.Fatalf("RiskStudents before approve: %v", err)
	}
	if len(riskBefore) != 0 {
		t.Fatalf("expected 0 risk students when only late/at_dean exist, got %+v", riskBefore)
	}

	// После утверждения rep1 студент попадает в группу риска с 1 пропуском.
	if _, err := pool.Exec(ctx, `UPDATE reports SET status = 'approved' WHERE id = $1`, rep1); err != nil {
		t.Fatalf("approve rep1: %v", err)
	}
	todayD1After, err := svc.Today(ctx, d1, &facID)
	if err != nil {
		t.Fatalf("Today d1 after approve: %v", err)
	}
	if todayD1After.IsPreliminary {
		t.Fatalf("expected is_preliminary=false after all expected reports approved, got %+v", todayD1After)
	}
	riskAfter, err := svc.RiskStudents(ctx, d1, d2, 1, &facID)
	if err != nil {
		t.Fatalf("RiskStudents after approve: %v", err)
	}
	if len(riskAfter) != 1 || riskAfter[0].AbsencesTotal != 1 {
		t.Fatalf("expected 1 risk student with 1 absence, got %+v", riskAfter)
	}
}
