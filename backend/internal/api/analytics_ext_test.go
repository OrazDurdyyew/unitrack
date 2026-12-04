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
	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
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

func TestHTTP_ExtendedAnalyticsScopeExportAndStudentHistory(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	structSvc := structure.NewService(pool)

	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          users.NewService(users.NewRepo(pool)),
		Structure:      structSvc,
		Students:       students.NewService(pool),
		Reasons:        reasons.NewService(pool),
		Calendar:       calendar.NewService(pool),
		Reports:        reports.NewService(pool),
		ChangeRequests: changerequests.NewService(pool),
		Notifications:  notifications.NewService(pool),
		Analytics:      analytics.NewService(pool),
		Audit:          audit.NewService(pool),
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

	facA, err := structSvc.CreateFaculty(ctx, "EA1", "Analytics Fac A")
	if err != nil {
		t.Fatalf("create facA: %v", err)
	}
	facB, err := structSvc.CreateFaculty(ctx, "EB1", "Analytics Fac B")
	if err != nil {
		t.Fatalf("create facB: %v", err)
	}
	grpA, err := structSvc.CreateStudyGroup(ctx, facA.ID, "EA-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create grpA: %v", err)
	}
	grpB, err := structSvc.CreateStudyGroup(ctx, facB.ID, "EB-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create grpB: %v", err)
	}

	var stuB, deanA, rectorID, rtID, repID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id) VALUES ('Student B', 'EB-ST-1', $1) RETURNING id`, grpB.ID).Scan(&stuB); err != nil {
		t.Fatalf("insert stuB: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_ea', 'Dean EA', 'h', 'dean', $1) RETURNING id`, facA.ID).Scan(&deanA); err != nil {
		t.Fatalf("insert deanA: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_ea', 'Rector EA', 'h', 'rector', NULL) RETURNING id`).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select rt: %v", err)
	}

	repDate := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	if err := pool.QueryRow(ctx, `INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status, submitted_at) VALUES ($1, $2, $3, $4, 'morning', $5, 'approved', $6) RETURNING id`,
		rtID, grpB.ID, facB.ID, repDate, rectorID, repDate.Add(4*time.Hour)).Scan(&repID); err != nil {
		t.Fatalf("insert rep: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO report_items (report_id, student_id, state) VALUES ($1, $2, 'present')`, repID, stuB); err != nil {
		t.Fatalf("insert item: %v", err)
	}
	_ = grpA

	facAStr := facA.ID.String()
	deanTok, err := tm.IssueAccess(deanA.String(), "dean_ea", platformauth.RoleDean, &facAStr)
	if err != nil {
		t.Fatalf("dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_ea", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("rector token: %v", err)
	}

	get := func(tok, path string) (*http.Response, []byte) {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1"+path, nil)
		if rErr != nil {
			t.Fatalf("new req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do req: %v", dErr)
		}
		body, rErr := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if rErr != nil {
			t.Fatalf("read body: %v", rErr)
		}
		return resp, body
	}

	// Dean of facA must get 403 on facB analytics and on stuB attendance history.
	if resp, _ := get(deanTok, "/analytics/dynamics?faculty_id="+facB.ID.String()); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dean cross-faculty dynamics = %d, want 403", resp.StatusCode)
	}
	if resp, _ := get(deanTok, "/analytics/discipline?faculty_id="+facB.ID.String()); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dean cross-faculty discipline = %d, want 403", resp.StatusCode)
	}
	if resp, _ := get(deanTok, "/students/"+stuB.String()+"/attendance"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("dean cross-faculty student attendance = %d, want 403", resp.StatusCode)
	}

	// Rector gets 200 on dynamics, discipline, student attendance, and valid .xlsx export.
	resp, body := get(rectorTok, "/analytics/dynamics?date_from=2026-12-01&date_to=2026-12-05")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rector dynamics = %d: %s", resp.StatusCode, string(body))
	}
	var dyn gen.DynamicsResponse
	if err := json.Unmarshal(body, &dyn); err != nil || len(dyn.Items) != 1 {
		t.Fatalf("unexpected dynamics payload: %v, len=%d", err, len(dyn.Items))
	}

	resp, body = get(rectorTok, "/analytics/discipline?date=2026-12-04")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rector discipline = %d: %s", resp.StatusCode, string(body))
	}

	resp, body = get(rectorTok, "/students/"+stuB.String()+"/attendance")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rector student attendance = %d: %s", resp.StatusCode, string(body))
	}

	resp, body = get(rectorTok, "/analytics/export.xlsx?kind=dynamics&date_from=2026-12-01&date_to=2026-12-05")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export xlsx = %d: %s", resp.StatusCode, string(body))
	}
	rows, err := imports.ReadXLSX(body)
	if err != nil || len(rows) < 2 {
		t.Fatalf("invalid xlsx response: len=%d err=%v", len(rows), err)
	}
}
