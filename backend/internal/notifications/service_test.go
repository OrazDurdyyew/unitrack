package notifications_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/notifications"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestNotifications_Reminders7DaysAnd3DaysNoDuplicate(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := notifications.NewService(pool)

	var facID, grpID, deanID, viceID, rtID, repID, crOldID, cr3dID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FA', 'Fac A') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'A-101', 2026, 'morning') RETURNING id`, facID).Scan(&grpID); err != nil {
		t.Fatalf("insert group: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean1', 'Dean 1', 'h', 'dean', $1) RETURNING id`, facID).Scan(&deanID); err != nil {
		t.Fatalf("insert dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vice1', 'Vice 1', 'h', 'vice_dean', $1) RETURNING id`, facID).Scan(&viceID); err != nil {
		t.Fatalf("insert vice_dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report_type: %v", err)
	}
	today := time.Now().UTC().Format("2006-01-02")
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status) VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id`, rtID, grpID, facID, today, viceID).Scan(&repID); err != nil {
		t.Fatalf("insert report: %v", err)
	}

	// Запрос старше 8 дней без предварительных напоминаний.
	if err := pool.QueryRow(ctx, `
		INSERT INTO change_requests (report_id, author_id, target_stage, reason, changes_json, created_at)
		VALUES ($1, $2, 'dean', 'Старый запрос 8 дней', '[]'::jsonb, now() - interval '8 days')
		RETURNING id
	`, repID, viceID).Scan(&crOldID); err != nil {
		t.Fatalf("insert old CR: %v", err)
	}
	// Запрос 4 дня — должен получить только 3-дневное напоминание.
	if err := pool.QueryRow(ctx, `
		INSERT INTO change_requests (report_id, author_id, target_stage, reason, changes_json, created_at)
		VALUES ($1, $2, 'dean', 'Запрос 4 дня', '[]'::jsonb, now() - interval '4 days')
		RETURNING id
	`, repID, viceID).Scan(&cr3dID); err != nil {
		t.Fatalf("insert 4d CR: %v", err)
	}

	if err := svc.RunScheduledMaintenance(ctx); err != nil {
		t.Fatalf("RunScheduledMaintenance run 1: %v", err)
	}
	// Второй запуск сразу же НЕ должен отправлять дублирующее 3-дневное напоминание для 8-дневного запроса.
	if err := svc.RunScheduledMaintenance(ctx); err != nil {
		t.Fatalf("RunScheduledMaintenance run 2: %v", err)
	}

	items, unread, err := svc.ListForUser(ctx, deanID, false, 50)
	if err != nil {
		t.Fatalf("ListForUser: %v", err)
	}
	if len(items) != 2 || unread != 2 {
		t.Fatalf("expected exactly 2 reminders (7d for old, 3d for 4d), got len=%d unread=%d", len(items), unread)
	}

	var r3, r7 *time.Time
	if err := pool.QueryRow(ctx, `SELECT reminded_3d_at, reminded_7d_at FROM change_requests WHERE id = $1`, crOldID).Scan(&r3, &r7); err != nil {
		t.Fatalf("check reminded timestamps: %v", err)
	}
	if r3 == nil || r7 == nil {
		t.Fatalf("expected both reminded_3d_at and reminded_7d_at set on 8d CR, got r3=%v r7=%v", r3, r7)
	}
}
