package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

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

func TestHTTP_PermanentDeleteStudentAndRemovalReasonsSettings(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	t.Cleanup(platformauth.ClearRolePermissionsOverrides)

	structSvc := structure.NewService(pool)
	studentSvc := students.NewService(pool)
	settingsSvc := settings.NewService(pool)
	reportsSvc := reports.NewService(pool)
	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          users.NewService(users.NewRepo(pool)),
		Structure:      structSvc,
		Students:       studentSvc,
		Reasons:        reasons.NewService(pool),
		Calendar:       calendar.NewService(pool),
		Reports:        reportsSvc,
		ChangeRequests: changerequests.NewService(pool),
		Notifications:  notifications.NewService(pool),
		Analytics:      analytics.NewService(pool),
		Audit:          audit.NewService(pool),
		Settings:       settingsSvc,
	})
	handler := httpserver.NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		srv,
		platformauth.OptionalAuth(tm),
		idempotency.Middleware(idempotency.NewPGStore(pool)),
	)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	facA, err := structSvc.CreateFaculty(ctx, "FACA", "Faculty A")
	if err != nil {
		t.Fatalf("create facA: %v", err)
	}
	facB, err := structSvc.CreateFaculty(ctx, "FACB", "Faculty B")
	if err != nil {
		t.Fatalf("create facB: %v", err)
	}
	grpA, err := structSvc.CreateStudyGroup(ctx, facA.ID, "FA-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create grpA: %v", err)
	}

	var adminID, deanBID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('adm_del', 'Admin Delete', 'h', 'admin', NULL) RETURNING id`).Scan(&adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_b', 'Dean B', 'h', 'dean', $1) RETURNING id`, facB.ID).Scan(&deanBID); err != nil {
		t.Fatalf("insert deanB: %v", err)
	}

	adminTok, err := tm.IssueAccess(adminID.String(), "adm_del", platformauth.RoleAdmin, nil)
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}
	facBStr := facB.ID.String()
	deanBTok, err := tm.IssueAccess(deanBID.String(), "dean_b", platformauth.RoleDean, &facBStr)
	if err != nil {
		t.Fatalf("deanB token: %v", err)
	}

	doJSON := func(tok, method, path string, payload any) (int, []byte) {
		var bodyReader io.Reader
		if payload != nil {
			b, mErr := json.Marshal(payload)
			if mErr != nil {
				t.Fatalf("marshal payload: %v", mErr)
			}
			bodyReader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequestWithContext(ctx, method, ts.URL+"/api/v1"+path, bodyReader)
		if rErr != nil {
			t.Fatalf("new req: %v", rErr)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do req: %v", dErr)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, b
	}

	// 1. Администратор настраивает причины удаления для университета: создаёт, изменяет, удаляет другую.
	code, listRaw := doJSON(adminTok, http.MethodGet, "/settings/student-removal-reasons", nil)
	if code != http.StatusOK {
		t.Fatalf("GET removal reasons = %d: %s", code, string(listRaw))
	}
	var listResp struct {
		Items []gen.StudentRemovalReason `json:"items"`
	}
	if err := json.Unmarshal(listRaw, &listResp); err != nil || len(listResp.Items) < 5 {
		t.Fatalf("expected seeded reasons >= 5, got err=%v items=%d", err, len(listResp.Items))
	}

	code, createdRaw := doJSON(adminTok, http.MethodPost, "/settings/student-removal-reasons", map[string]any{
		"name":             "Отчисление по приказу деканата",
		"requires_comment": true,
		"sort_order":       15,
	})
	if code != http.StatusCreated {
		t.Fatalf("POST removal reason = %d: %s", code, string(createdRaw))
	}
	var customReason gen.StudentRemovalReason
	if err := json.Unmarshal(createdRaw, &customReason); err != nil {
		t.Fatalf("unmarshal created reason: %v", err)
	}

	code, updRaw := doJSON(adminTok, http.MethodPatch, "/settings/student-removal-reasons/"+customReason.Id.String(), map[string]any{
		"name": "Отчисление по приказу ректора",
	})
	if code != http.StatusOK {
		t.Fatalf("PATCH removal reason = %d: %s", code, string(updRaw))
	}
	_ = json.Unmarshal(updRaw, &customReason)
	if customReason.Name != "Отчисление по приказу ректора" {
		t.Fatalf("unexpected updated name: %s", customReason.Name)
	}

	// Безвозвратное удаление одной из старых причин.
	code, _ = doJSON(adminTok, http.MethodDelete, "/settings/student-removal-reasons/"+listResp.Items[0].Id.String(), nil)
	if code != http.StatusNoContent {
		t.Fatalf("DELETE removal reason = %d, want 204", code)
	}

	// 2. Создаём студента и привязанную отметку посещаемости в report_items.
	st, err := studentSvc.Create(ctx, students.CreateInput{
		FullName:          "Nazarow Döwlet",
		StudentCardNumber: "DEL-2026-01",
		GroupID:           grpA.ID,
	})
	if err != nil {
		t.Fatalf("create student: %v", err)
	}
	var reportTypeID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types LIMIT 1`).Scan(&reportTypeID); err != nil {
		t.Fatalf("select report type: %v", err)
	}
	var reportID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, title, author_id, status)
		VALUES ($1, $2, $3, '2026-12-08', 'morning', '', $4, 'draft')
		RETURNING id
	`, reportTypeID, grpA.ID, facA.ID, adminID).Scan(&reportID); err != nil {
		t.Fatalf("insert report: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO report_items (report_id, student_id, state)
		VALUES ($1, $2, 'present')
	`, reportID, st.ID); err != nil {
		t.Fatalf("insert report_item: %v", err)
	}

	// 3. Проверка валидации и области доступа:
	// без reason_id -> 400
	code, _ = doJSON(adminTok, http.MethodDelete, "/students/"+st.ID.String(), nil)
	if code != http.StatusBadRequest {
		t.Fatalf("DELETE without reason_id = %d, want 400", code)
	}
	// причина с requires_comment=true без comment -> 400
	code, _ = doJSON(adminTok, http.MethodDelete, "/students/"+st.ID.String()+"?reason_id="+customReason.Id.String(), nil)
	if code != http.StatusBadRequest {
		t.Fatalf("DELETE without required comment = %d, want 400", code)
	}
	// декан другого факультета -> 403
	code, _ = doJSON(deanBTok, http.MethodDelete, "/students/"+st.ID.String()+"?reason_id="+customReason.Id.String()+"&comment=Order+42", nil)
	if code != http.StatusForbidden {
		t.Fatalf("DELETE from other faculty dean = %d, want 403", code)
	}

	// 4. Успешное окончательное удаление студента с причиной и номером приказа.
	q := url.Values{}
	q.Set("reason_id", customReason.Id.String())
	q.Set("comment", "Buyruk 42")
	code, delBody := doJSON(adminTok, http.MethodDelete, "/students/"+st.ID.String()+"?"+q.Encode(), nil)
	if code != http.StatusNoContent {
		t.Fatalf("DELETE student = %d: %s", code, string(delBody))
	}

	// Студент полностью отсутствует в БД.
	code, _ = doJSON(adminTok, http.MethodGet, "/students/"+st.ID.String(), nil)
	if code != http.StatusNotFound {
		t.Fatalf("GET deleted student = %d, want 404", code)
	}

	// В аудите сохранена причина и комментарий.
	var action string
	var newValRaw []byte
	if err := pool.QueryRow(ctx, `
		SELECT action, new_value
		FROM audit_log
		WHERE entity_type = 'student' AND entity_id = $1 AND action = 'deleted'
		ORDER BY created_at DESC LIMIT 1
	`, st.ID).Scan(&action, &newValRaw); err != nil {
		t.Fatalf("query audit_log: %v", err)
	}
	var auditDetails map[string]any
	if err := json.Unmarshal(newValRaw, &auditDetails); err != nil {
		t.Fatalf("unmarshal audit new_value: %v", err)
	}
	if auditDetails["reason_name"] != customReason.Name || auditDetails["comment"] != "Buyruk 42" {
		t.Fatalf("unexpected audit details: %+v", auditDetails)
	}
}
