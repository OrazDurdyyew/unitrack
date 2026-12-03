package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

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
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

type scopeFixture struct {
	server *httptest.Server
	tokens *platformauth.TokenManager
	pool   *pgxpool.Pool
}

func newScopeFixture(t *testing.T) *scopeFixture {
	t.Helper()
	pool := testdb.New(t)
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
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
		Audit:          audit.NewService(pool),
		Settings:       settings.NewService(pool),
	})
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := httpserver.NewRouter(log, srv, platformauth.OptionalAuth(tm))
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return &scopeFixture{server: ts, tokens: tm, pool: pool}
}

func (f *scopeFixture) bearer(t *testing.T, uid uuid.UUID, username string, role platformauth.Role, fid *uuid.UUID) string {
	t.Helper()
	var fidStr *string
	if fid != nil {
		s := fid.String()
		fidStr = &s
	}
	tok, err := f.tokens.IssueAccess(uid.String(), username, role, fidStr)
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}
	return "Bearer " + tok
}

func (f *scopeFixture) do(t *testing.T, method, path, authHeader string, body any) *http.Response {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		rdr = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(context.Background(), method, f.server.URL+"/api/v1"+path, rdr)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if authHeader != "" {
		req.Header.Set("Authorization", authHeader)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", "UniTrackTestAgent/1.0")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("Do %s %s: %v", method, path, err)
	}
	return res
}

func TestScope_FacultyAndCuratorIsolationAndPhoneProtection(t *testing.T) {
	fx := newScopeFixture(t)
	ctx := context.Background()

	var facA, facB uuid.UUID
	if err := fx.pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FA', 'Faculty A') RETURNING id`).Scan(&facA); err != nil {
		t.Fatalf("insert facA: %v", err)
	}
	if err := fx.pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FB', 'Faculty B') RETURNING id`).Scan(&facB); err != nil {
		t.Fatalf("insert facB: %v", err)
	}

	var deanA, deanB, viceA, teacherA, teacherOther uuid.UUID
	mustUser := func(username, role string, fid *uuid.UUID) uuid.UUID {
		var id uuid.UUID
		if err := fx.pool.QueryRow(ctx, `
			INSERT INTO users (username, full_name, password_hash, role, faculty_id)
			VALUES ($1, $1, 'h', $2, $3) RETURNING id
		`, username, role, fid).Scan(&id); err != nil {
			t.Fatalf("insert user %s: %v", username, err)
		}
		return id
	}
	deanA = mustUser("deanA", "dean", &facA)
	deanB = mustUser("deanB", "dean", &facB)
	viceA = mustUser("viceA", "vice_dean", &facA)
	teacherA = mustUser("teacherA", "teacher", &facA)
	teacherOther = mustUser("teacherOther", "teacher", &facA)

	var grpA1, grpA2, grpB uuid.UUID
	if err := fx.pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift, curator_id) VALUES ($1, 'A-101', 2026, 'morning', $2) RETURNING id`, facA, teacherA).Scan(&grpA1); err != nil {
		t.Fatalf("insert grpA1: %v", err)
	}
	if err := fx.pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift, curator_id) VALUES ($1, 'A-102', 2026, 'morning', $2) RETURNING id`, facA, teacherOther).Scan(&grpA2); err != nil {
		t.Fatalf("insert grpA2: %v", err)
	}
	if err := fx.pool.QueryRow(ctx, `INSERT INTO study_groups (faculty_id, name, admission_year, shift) VALUES ($1, 'B-101', 2026, 'morning') RETURNING id`, facB).Scan(&grpB); err != nil {
		t.Fatalf("insert grpB: %v", err)
	}

	var stuA1, stuB uuid.UUID
	if err := fx.pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id, phone) VALUES ('Stu A1', 'CARD-A1', $1, '+99361000011') RETURNING id`, grpA1).Scan(&stuA1); err != nil {
		t.Fatalf("insert stuA1: %v", err)
	}
	if err := fx.pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id, phone) VALUES ('Stu A2', 'CARD-A2', $1, '+99361000022') RETURNING id`, grpA2).Scan(new(uuid.UUID)); err != nil {
		t.Fatalf("insert stuA2: %v", err)
	}
	if err := fx.pool.QueryRow(ctx, `INSERT INTO students (full_name, student_card_number, group_id, phone) VALUES ('Stu B', 'CARD-B1', $1, '+99361000099') RETURNING id`, grpB).Scan(&stuB); err != nil {
		t.Fatalf("insert stuB: %v", err)
	}

	var rtID uuid.UUID
	if err := fx.pool.QueryRow(ctx, `SELECT id FROM report_types WHERE code = 'morning_lineup'`).Scan(&rtID); err != nil {
		t.Fatalf("select report_type: %v", err)
	}
	var repB uuid.UUID
	today := time.Now().UTC().Format("2006-01-02")
	if err := fx.pool.QueryRow(ctx, `
		INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, author_id, status)
		VALUES ($1, $2, $3, $4, 'morning', $5, 'at_dean') RETURNING id
	`, rtID, grpB, facB, today, deanB).Scan(&repB); err != nil {
		t.Fatalf("insert repB: %v", err)
	}

	tokDeanA := fx.bearer(t, deanA, "deanA", platformauth.RoleDean, &facA)
	tokViceA := fx.bearer(t, viceA, "viceA", platformauth.RoleViceDean, &facA)
	tokTeacherA := fx.bearer(t, teacherA, "teacherA", platformauth.RoleTeacher, &facA)

	// 1. Декан факультета A получает 403 при попытке просмотра или утверждения отчёта факультета B.
	res := fx.do(t, http.MethodGet, "/reports/"+repB.String(), tokDeanA, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("deanA GET repB = %d, want 403", res.StatusCode)
	}
	res = fx.do(t, http.MethodPost, "/reports/"+repB.String()+"/approve", tokDeanA, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("deanA POST approve repB = %d, want 403", res.StatusCode)
	}

	// 2. Замдекан факультета A получает 403 при создании студента или отчёта в группе факультета B.
	res = fx.do(t, http.MethodPost, "/students", tokViceA, map[string]any{
		"full_name":           "Чужой",
		"student_card_number": "BAD-1",
		"group_id":            grpB,
	})
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("viceA create student in grpB = %d, want 403", res.StatusCode)
	}

	// 3. Замдекан не имеет права curators:assign -> 403 при назначении куратора; декан с non-teacher -> 400; декан с null -> снимает куратора; декан возвращает teacherA -> 200.
	res = fx.do(t, http.MethodPatch, "/study-groups/"+grpA1.String(), tokViceA, map[string]any{"curator_id": teacherOther})
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("viceA assign curator = %d, want 403", res.StatusCode)
	}
	res = fx.do(t, http.MethodPatch, "/study-groups/"+grpA1.String(), tokDeanA, map[string]any{"curator_id": viceA})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("deanA assign non-teacher curator = %d, want 400", res.StatusCode)
	}
	res = fx.do(t, http.MethodPatch, "/study-groups/"+grpA1.String(), tokDeanA, map[string]any{"curator_id": nil})
	var grpCleared gen.StudyGroup
	if err := json.NewDecoder(res.Body).Decode(&grpCleared); err != nil {
		res.Body.Close()
		t.Fatalf("decode cleared group: %v", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || grpCleared.CuratorId != nil {
		t.Fatalf("expected 200 with cleared curator, got %d %+v", res.StatusCode, grpCleared)
	}
	res = fx.do(t, http.MethodPatch, "/study-groups/"+grpA1.String(), tokDeanA, map[string]any{"curator_id": teacherA})
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("deanA reassign teacherA = %d, want 200", res.StatusCode)
	}

	// 4. Преподаватель видит только свою курируемую группу (grpA1) и её телефон; чужой студент B -> 403.
	res = fx.do(t, http.MethodGet, "/students", tokTeacherA, nil)
	var stuResp gen.StudentListResponse
	if err := json.NewDecoder(res.Body).Decode(&stuResp); err != nil {
		res.Body.Close()
		t.Fatalf("decode teacher students: %v", err)
	}
	res.Body.Close()
	if len(stuResp.Items) != 1 || stuResp.Items[0].Id != stuA1 || stuResp.Items[0].Phone == nil || *stuResp.Items[0].Phone != "+99361000011" {
		t.Fatalf("unexpected teacher students: %+v", stuResp.Items)
	}
	res = fx.do(t, http.MethodGet, "/students/"+stuB.String(), tokTeacherA, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("teacherA GET stuB = %d, want 403", res.StatusCode)
	}

	// 5. Запрос карточки студента stuA1 деканом A создаёт запись в аудите с device_info; аудит декана A не показывает события факультета B.
	res = fx.do(t, http.MethodGet, "/students/"+stuA1.String(), tokDeanA, nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("deanA GET stuA1 = %d, want 200", res.StatusCode)
	}
	if _, err := fx.pool.Exec(ctx, `INSERT INTO audit_log (actor_id, action, entity_type, entity_id) VALUES ($1, 'approved', 'report', $2)`, deanB, repB); err != nil {
		t.Fatalf("insert facB audit: %v", err)
	}
	var deviceInfo *string
	if err := fx.pool.QueryRow(ctx, `SELECT device_info FROM audit_log WHERE actor_id = $1 AND entity_id = $2`, deanA, stuA1).Scan(&deviceInfo); err != nil {
		t.Fatalf("query audit device_info: %v", err)
	}
	if deviceInfo == nil || *deviceInfo != "UniTrackTestAgent/1.0" {
		t.Fatalf("deviceInfo = %v, want UniTrackTestAgent/1.0", deviceInfo)
	}
	res = fx.do(t, http.MethodGet, "/audit", tokDeanA, nil)
	var auditResp gen.AuditLogListResponse
	if err := json.NewDecoder(res.Body).Decode(&auditResp); err != nil {
		res.Body.Close()
		t.Fatalf("decode dean audit: %v", err)
	}
	res.Body.Close()
	for _, entry := range auditResp.Items {
		if entry.ActorId == deanB {
			t.Fatalf("deanA saw deanB audit entry: %+v", entry)
		}
	}
}
