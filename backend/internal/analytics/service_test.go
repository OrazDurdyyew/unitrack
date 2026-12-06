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
	todayD2, err := svc.Today(ctx, d2, &facID)
	if err != nil {
		t.Fatalf("Today d2: %v", err)
	}
	if todayD2.AbsentCount != 0 || todayD2.LateCount != 1 || todayD2.AttendancePercent != 100 {
		t.Fatalf("expected late to count in LateCount=1 with AbsentCount=0 and 100%% attendance, got %+v", todayD2)
	}
	dyn, err := svc.Dynamics(ctx, d1, d2, &facID)
	if err != nil || len(dyn) != 2 || dyn[1].LateCount != 1 || dyn[1].AbsentCount != 0 || dyn[1].AttendancePercent != 100 {
		t.Fatalf("expected dynamics late_count=1 absent=0 attendance=100, got %+v err=%v", dyn, err)
	}
	riskAfter, err := svc.RiskStudents(ctx, d1, d2, 1, &facID)
	if err != nil {
		t.Fatalf("RiskStudents after approve: %v", err)
	}
	if len(riskAfter) != 1 || riskAfter[0].AbsencesTotal != 1 {
		t.Fatalf("expected 1 risk student with 1 absence, got %+v", riskAfter)
	}
}

func TestAnalytics_ExtendedDynamicsReasonsDisciplineCalendarAndHistory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := analytics.NewService(pool)

	var facID, grpID, authorID, stuID, rtLineup, otherReasonID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('EXT', 'Extended Fac') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'EX-101', 2026, 'morning') RETURNING id`, facID).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean_ext', 'Vice Dean Ext', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&authorID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Berdiýew Ata', 'EX-1', $1) RETURNING id`, grpID).Scan(&stuID); err != nil {
		t.Fatalf("insert student: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtLineup); err != nil {
		t.Fatalf("select morning_lineup: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM absence_reasons WHERE code = 'other'`).Scan(&otherReasonID); err != nil {
		t.Fatalf("select other reason: %v", err)
	}

	// 2026-12-03 (Thursday): submitted at 11:30 Ashgabat (06:30 UTC) vs due_time 10:00 -> late.
	dLate := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	subLate := time.Date(2026, 12, 3, 6, 30, 0, 0, time.UTC)
	// 2026-12-04 (Friday): submitted at 09:15 Ashgabat (04:15 UTC) vs due_time 10:00 -> on_time.
	dOnTime := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	subOnTime := time.Date(2026, 12, 4, 4, 15, 0, 0, time.UTC)
	// 2026-12-05 (Saturday): no report -> missing; 2026-12-12 marked holiday -> morning_lineup NOT expected.
	dMissing := time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)
	dHoliday := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)

	var repLate, repOnTime uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status, submitted_at) VALUES ($1, $2, $3, $4, 'morning', $5, 'approved', $6) RETURNING id`,
		rtLineup, grpID, facID, dLate, authorID, subLate).Scan(&repLate); err != nil {
		t.Fatalf("insert repLate: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status, submitted_at) VALUES ($1, $2, $3, $4, 'morning', $5, 'approved', $6) RETURNING id`,
		rtLineup, grpID, facID, dOnTime, authorID, subOnTime).Scan(&repOnTime); err != nil {
		t.Fatalf("insert repOnTime: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO report_items (report_id, student_id, state, reason_id, comment, document_provided)
		VALUES
			($1, $2, 'absent', $3, 'Соревнования', true),
			($4, $2, 'present', NULL, NULL, false)
	`, repLate, stuID, otherReasonID, repOnTime); err != nil {
		t.Fatalf("insert items: %v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO academic_calendar (date, day_type, is_working_day, title) VALUES ($1, 'holiday', false, 'День нейтралитета')`, dHoliday); err != nil {
		t.Fatalf("insert holiday: %v", err)
	}

	dyn, err := svc.Dynamics(ctx, dLate, dOnTime, &facID)
	if err != nil {
		t.Fatalf("Dynamics: %v", err)
	}
	if len(dyn) != 2 || dyn[0].AbsentCount != 1 || dyn[1].PresentCount != 1 {
		t.Fatalf("unexpected dynamics: %+v", dyn)
	}

	reasonsSum, err := svc.ReasonsBreakdown(ctx, dLate, dOnTime, &facID)
	if err != nil {
		t.Fatalf("ReasonsBreakdown: %v", err)
	}
	if reasonsSum.TotalAbsences != 1 || len(reasonsSum.Items) != 1 || len(reasonsSum.OtherComments) != 1 || reasonsSum.OtherComments[0].Comment != "Соревнования" {
		t.Fatalf("unexpected reasons breakdown: %+v", reasonsSum)
	}

	discLate, err := svc.Discipline(ctx, dLate, &facID)
	if err != nil {
		t.Fatalf("Discipline late: %v", err)
	}
	if discLate.LateCount != 1 || discLate.OnTimeCount != 0 {
		t.Fatalf("expected 1 late, got %+v", discLate)
	}

	discOnTime, err := svc.Discipline(ctx, dOnTime, &facID)
	if err != nil {
		t.Fatalf("Discipline on_time: %v", err)
	}
	if discOnTime.OnTimeCount != 1 || discOnTime.LateCount != 0 {
		t.Fatalf("expected 1 on_time, got %+v", discOnTime)
	}

	discMissing, err := svc.Discipline(ctx, dMissing, &facID)
	if err != nil {
		t.Fatalf("Discipline missing: %v", err)
	}
	if discMissing.MissingCount != 1 {
		t.Fatalf("expected 1 missing, got %+v", discMissing)
	}

	discHoliday, err := svc.Discipline(ctx, dHoliday, &facID)
	if err != nil {
		t.Fatalf("Discipline holiday: %v", err)
	}
	if discHoliday.IsWorkingDay || discHoliday.ExpectedCount != 0 {
		t.Fatalf("expected holiday expected_count=0, got %+v", discHoliday)
	}

	todayHoliday, err := svc.Today(ctx, dHoliday, &facID)
	if err != nil {
		t.Fatalf("Today holiday: %v", err)
	}
	if todayHoliday.IsWorkingDay || todayHoliday.DayType != "holiday" || todayHoliday.MissingReportsCount != 0 {
		t.Fatalf("unexpected Today on holiday: %+v", todayHoliday)
	}

	hist, err := svc.StudentAttendanceHistory(ctx, stuID, 20)
	if err != nil {
		t.Fatalf("StudentAttendanceHistory: %v", err)
	}
	if len(hist) != 2 || hist[0].State != "present" || hist[1].State != "absent" {
		t.Fatalf("unexpected student history: %+v", hist)
	}
}
