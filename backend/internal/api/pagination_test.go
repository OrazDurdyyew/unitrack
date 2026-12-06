package api_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/audit"
	"github.com/OrazDurdyyew/unitrack/backend/internal/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/calendar"
	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	"github.com/OrazDurdyyew/unitrack/backend/internal/health"
	"github.com/OrazDurdyyew/unitrack/backend/internal/notifications"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/idempotency"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func TestHTTP_CursorPaginationAndScopedFilters(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	auditSvc := audit.NewService(pool)

	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          users.NewService(users.NewRepo(pool)),
		Structure:      structure.NewService(pool),
		Students:       students.NewService(pool),
		Reasons:        reasons.NewService(pool),
		Calendar:       calendar.NewService(pool),
		Reports:        reports.NewService(pool),
		ChangeRequests: changerequests.NewService(pool),
		Notifications:  notifications.NewService(pool),
		Analytics:      analytics.NewService(pool),
		Audit:          auditSvc,
		Settings:       settings.NewService(pool),
	})
	handler := httpserver.NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		srv,
		platformauth.OptionalAuth(tm),
		idempotency.Middleware(idempotency.NewPGStore(pool)),
	)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	var facA, facB, grpA, grpB, deanA, rectorID, rtID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('PA', 'Fac A') RETURNING id`).Scan(&facA); err != nil {
		t.Fatalf("insert facA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('PB', 'Fac B') RETURNING id`).Scan(&facB); err != nil {
		t.Fatalf("insert facB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'PA-1', 2026, 'morning') RETURNING id`, facA).Scan(&grpA); err != nil {
		t.Fatalf("insert grpA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'PB-1', 2026, 'morning') RETURNING id`, facB).Scan(&grpB); err != nil {
		t.Fatalf("insert grpB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_pa', 'Dean PA', 'h', 'dean', $1) RETURNING id`, facA).Scan(&deanA); err != nil {
		t.Fatalf("insert deanA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_p', 'Rector P', 'h', 'rector', NULL) RETURNING id`, nil...).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select rt: %v", err)
	}

	stSvc := students.NewService(pool)
	for _, sc := range []struct {
		name, card string
		grp        uuid.UUID
	}{
		{"Студент A1", "PC-A1", grpA},
		{"Студент A2", "PC-A2", grpA},
		{"Студент A3", "PC-A3", grpA},
		{"Студент B1", "PC-B1", grpB},
	} {
		if _, err := stSvc.Create(ctx, students.CreateInput{FullName: sc.name, StudentCardNumber: sc.card, GroupID: sc.grp}); err != nil {
			t.Fatalf("create student: %v", err)
		}
	}

	ashTZ := time.FixedZone("Asia/Ashgabat", 5*3600)
	nowAsh := time.Now().In(ashTZ)
	d := time.Date(nowAsh.Year(), nowAsh.Month(), nowAsh.Day(), 0, 0, 0, 0, time.UTC)
	repSvc := reports.NewService(pool)
	for i := 0; i < 3; i++ {
		for d.Weekday() == time.Sunday {
			d = d.AddDate(0, 0, -1)
		}
		if _, err := repSvc.Create(ctx, reports.CreateInput{
			ReportTypeID: rtID,
			GroupID:      grpA,
			ReportDate:   d,
			AuthorID:     deanA,
		}); err != nil {
			t.Fatalf("create report %d: %v", i, err)
		}
		d = d.AddDate(0, 0, -1)
		if err := auditSvc.Record(ctx, deanA, "report_created", "report", nil, nil, map[string]int{"i": i}); err != nil {
			t.Fatalf("record audit %d: %v", i, err)
		}
	}

	facAStr := facA.String()
	deanTok, err := tm.IssueAccess(deanA.String(), "dean_pa", platformauth.RoleDean, &facAStr)
	if err != nil {
		t.Fatalf("issue dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_p", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("issue rector token: %v", err)
	}

	getJSON := func(path, token string, out any) int {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1"+path, nil)
		if rErr != nil {
			t.Fatalf("NewRequest: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		res, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do: %v", dErr)
		}
		defer res.Body.Close()
		if out != nil && res.StatusCode == http.StatusOK {
			if err := json.NewDecoder(res.Body).Decode(out); err != nil {
				t.Fatalf("decode %s: %v", path, err)
			}
		}
		return res.StatusCode
	}

	// 1. Декан факультета A не может фильтровать по факультету B или группе B.
	if st := getJSON("/students?faculty_id="+facB.String(), deanTok, nil); st != http.StatusForbidden {
		t.Fatalf("dean students facB = %d, want 403", st)
	}
	if st := getJSON("/reports?group_id="+grpB.String(), deanTok, nil); st != http.StatusForbidden {
		t.Fatalf("dean reports grpB = %d, want 403", st)
	}

	// 2. Курсорная пагинация студентов.
	var sP1, sP2 gen.StudentListResponse
	if st := getJSON("/students?limit=2", deanTok, &sP1); st != http.StatusOK {
		t.Fatalf("students p1 status = %d", st)
	}
	if len(sP1.Items) != 2 || !sP1.Page.HasMore || sP1.Page.NextCursor == nil {
		t.Fatalf("unexpected students p1: len=%d page=%+v", len(sP1.Items), sP1.Page)
	}
	if st := getJSON("/students?limit=2&cursor="+*sP1.Page.NextCursor, deanTok, &sP2); st != http.StatusOK {
		t.Fatalf("students p2 status = %d", st)
	}
	if len(sP2.Items) != 1 || sP2.Page.HasMore || sP2.Page.NextCursor != nil {
		t.Fatalf("unexpected students p2: len=%d page=%+v", len(sP2.Items), sP2.Page)
	}

	// 3. Курсорная пагинация отчётов и фильтр по факультету для ректора.
	var rP1, rP2 gen.ReportListResponse
	if st := getJSON("/reports?faculty_id="+facA.String()+"&limit=2", rectorTok, &rP1); st != http.StatusOK {
		t.Fatalf("reports p1 status = %d", st)
	}
	if len(rP1.Items) != 2 || !rP1.Page.HasMore || rP1.Page.NextCursor == nil {
		t.Fatalf("unexpected reports p1: len=%d page=%+v", len(rP1.Items), rP1.Page)
	}
	if st := getJSON("/reports?faculty_id="+facA.String()+"&limit=2&cursor="+*rP1.Page.NextCursor, rectorTok, &rP2); st != http.StatusOK {
		t.Fatalf("reports p2 status = %d", st)
	}
	if len(rP2.Items) != 1 || rP2.Page.HasMore {
		t.Fatalf("unexpected reports p2: len=%d page=%+v", len(rP2.Items), rP2.Page)
	}

	// 4. Курсорная пагинация журнала аудита.
	var aP1, aP2 gen.AuditLogListResponse
	if st := getJSON("/audit?limit=2", deanTok, &aP1); st != http.StatusOK {
		t.Fatalf("audit p1 status = %d", st)
	}
	if len(aP1.Items) != 2 || !aP1.Page.HasMore || aP1.Page.NextCursor == nil {
		t.Fatalf("unexpected audit p1: len=%d page=%+v", len(aP1.Items), aP1.Page)
	}
	if st := getJSON("/audit?limit=2&cursor="+*aP1.Page.NextCursor, deanTok, &aP2); st != http.StatusOK {
		t.Fatalf("audit p2 status = %d", st)
	}
	if len(aP2.Items) != 1 || aP2.Page.HasMore {
		t.Fatalf("unexpected audit p2: len=%d page=%+v", len(aP2.Items), aP2.Page)
	}
}
