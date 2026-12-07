package audit_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/audit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestAudit_RecordAndScopedPaginatedList(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := audit.NewService(pool)

	var fac1, fac2, actor1, actor2, grp2, stu2 uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('AF1', 'Audit Fac 1') RETURNING id`).Scan(&fac1); err != nil {
		t.Fatalf("insert fac1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('AF2', 'Audit Fac 2') RETURNING id`).Scan(&fac2); err != nil {
		t.Fatalf("insert fac2: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('aud1', 'Auditor One', 'h', 'dean', $1) RETURNING id`, fac1).Scan(&actor1); err != nil {
		t.Fatalf("insert actor1: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('aud2', 'Auditor Two', 'h', 'dean', $1) RETURNING id`, fac2).Scan(&actor2); err != nil {
		t.Fatalf("insert actor2: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'AF2-101', 2026, 'morning') RETURNING id`, fac2).Scan(&grp2); err != nil {
		t.Fatalf("insert grp2: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Aud Stu', 'AUD-1', $1) RETURNING id`, grp2).Scan(&stu2); err != nil {
		t.Fatalf("insert stu2: %v", err)
	}

	dev := "Mozilla/5.0 UnitrackTest"
	if err := svc.RecordWithDevice(ctx, actor1, &dev, "updated", "study_group", nil, map[string]string{"name": "A1"}, map[string]string{"name": "A2"}); err != nil {
		t.Fatalf("RecordWithDevice 1: %v", err)
	}
	if err := svc.Record(ctx, actor1, "created", "faculty", nil, nil, map[string]string{"code": "AF1"}); err != nil {
		t.Fatalf("Record 2: %v", err)
	}
	// Действие actor2 по студенту fac2: не должно попадать в выборку fac1.
	if err := svc.Record(ctx, actor2, "updated", "student", &stu2, nil, map[string]string{"status": "studying"}); err != nil {
		t.Fatalf("Record 3: %v", err)
	}

	all, err := svc.List(ctx, nil, 10)
	if err != nil || len(all) != 3 {
		t.Fatalf("List: len=%d err=%v", len(all), err)
	}
	if all[2].DeviceInfo == nil || *all[2].DeviceInfo != dev || all[2].OldValueText == nil || !strings.Contains(*all[2].OldValueText, "A1") {
		t.Fatalf("unexpected device/old_value in audit entry: %+v", all[2])
	}

	fac1Entries, err := svc.ListScoped(ctx, nil, &fac1, 10)
	if err != nil || len(fac1Entries) != 2 {
		t.Fatalf("ListScoped fac1: expected 2 entries, got len=%d err=%v", len(fac1Entries), err)
	}

	onlyFaculty := "faculty"
	facFiltered, err := svc.ListScoped(ctx, &onlyFaculty, &fac1, 10)
	if err != nil || len(facFiltered) != 1 || facFiltered[0].Action != "created" {
		t.Fatalf("ListScoped entity_type filter: got %+v err=%v", facFiltered, err)
	}

	p1, hasMore, err := svc.ListScopedPaginated(ctx, nil, &fac1, 1, 0)
	if err != nil || len(p1) != 1 || !hasMore {
		t.Fatalf("ListScopedPaginated page 1: len=%d hasMore=%v err=%v", len(p1), hasMore, err)
	}
	p2, hasMore2, err := svc.ListScopedPaginated(ctx, nil, &fac1, 1, 1)
	if err != nil || len(p2) != 1 || hasMore2 {
		t.Fatalf("ListScopedPaginated page 2: len=%d hasMore=%v err=%v", len(p2), hasMore2, err)
	}
}
