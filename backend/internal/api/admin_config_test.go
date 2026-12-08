package api_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestHTTP_OpenAPIAdminSettingsReportTypesAndHandover(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	t.Cleanup(platformauth.ClearRolePermissionsOverrides)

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

	fac, err := structSvc.CreateFaculty(ctx, "ADM", "Admin Fac")
	if err != nil {
		t.Fatalf("create faculty: %v", err)
	}
	var adminID, teacherID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('adm_cfg', 'Admin Config', 'h', 'admin', NULL) RETURNING id`).Scan(&adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('t_cfg', 'Teacher Config', 'h', 'teacher', $1) RETURNING id`, fac.ID).Scan(&teacherID); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}
	if _, err := structSvc.CreateStudyGroup(ctx, fac.ID, "AD-101", 2026, "morning", &teacherID); err != nil {
		t.Fatalf("create group: %v", err)
	}

	adminTok, err := tm.IssueAccess(adminID.String(), "adm_cfg", platformauth.RoleAdmin, nil)
	if err != nil {
		t.Fatalf("admin token: %v", err)
	}
	facStr := fac.ID.String()
	teacherTok, err := tm.IssueAccess(teacherID.String(), "t_cfg", platformauth.RoleTeacher, &facStr)
	if err != nil {
		t.Fatalf("teacher token: %v", err)
	}

	doReq := func(tok, method, path string, payload any) (int, []byte) {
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

	// 1. Публичный GET /settings/institution и запрет PATCH для teacher.
	st, b := doReq("", http.MethodGet, "/settings/institution", nil)
	if st != http.StatusOK {
		t.Fatalf("GET /settings/institution = %d: %s", st, string(b))
	}
	st, _ = doReq(teacherTok, http.MethodPatch, "/settings/institution", map[string]any{"institution_short_name": "X"})
	if st != http.StatusForbidden {
		t.Fatalf("teacher PATCH /settings/institution = %d, want 403", st)
	}
	st, b = doReq(adminTok, http.MethodPatch, "/settings/institution", map[string]any{"institution_short_name": "UTK", "dormitory_check_mode": "by_room"})
	if st != http.StatusOK {
		t.Fatalf("admin PATCH /settings/institution = %d: %s", st, string(b))
	}
	var inst gen.InstitutionSettings
	if err := json.Unmarshal(b, &inst); err != nil || inst.InstitutionShortName != "UTK" || inst.DormitoryCheckMode != gen.ByRoom {
		t.Fatalf("unexpected institution settings: err=%v resp=%+v", err, inst)
	}
	if inst.LogoUrl != nil {
		t.Fatalf("expected initial logo_url = nil, got %v", *inst.LogoUrl)
	}

	// 1b. Логотип университета: 404 пока не задан, 403 для teacher, 400 для SVG/текста, 200 для PNG, публичный GET, сохранение при PATCH, DELETE -> 204/404.
	st, _ = doReq("", http.MethodGet, "/settings/institution/logo", nil)
	if st != http.StatusNotFound {
		t.Fatalf("GET /settings/institution/logo (empty) = %d, want 404", st)
	}
	uploadLogo := func(tok, filename string, payload []byte) (int, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, fErr := mw.CreateFormFile("file", filename)
		if fErr != nil {
			t.Fatalf("create form file: %v", fErr)
		}
		if _, wErr := fw.Write(payload); wErr != nil {
			t.Fatalf("write form file: %v", wErr)
		}
		_ = mw.Close()
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1/settings/institution/logo", &buf)
		if rErr != nil {
			t.Fatalf("new upload req: %v", rErr)
		}
		if tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do upload req: %v", dErr)
		}
		rb, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, rb
	}
	pngBytes, decErr := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=")
	if decErr != nil {
		t.Fatalf("decode test png: %v", decErr)
	}
	st, _ = uploadLogo(teacherTok, "logo.png", pngBytes)
	if st != http.StatusForbidden {
		t.Fatalf("teacher POST /settings/institution/logo = %d, want 403", st)
	}
	st, _ = uploadLogo(adminTok, "bad.svg", []byte("<svg><script>alert(1)</script></svg>"))
	if st != http.StatusBadRequest {
		t.Fatalf("invalid svg upload = %d, want 400", st)
	}
	st, b = uploadLogo(adminTok, "logo.png", pngBytes)
	if st != http.StatusOK {
		t.Fatalf("admin POST /settings/institution/logo = %d: %s", st, string(b))
	}
	if err := json.Unmarshal(b, &inst); err != nil || inst.LogoUrl == nil || !strings.HasPrefix(*inst.LogoUrl, "/api/v1/settings/institution/logo?v=") {
		t.Fatalf("expected non-null logo_url, got err=%v resp=%+v", err, inst)
	}
	logoReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/settings/institution/logo", nil)
	logoResp, logoErr := ts.Client().Do(logoReq)
	if logoErr != nil {
		t.Fatalf("GET logo: %v", logoErr)
	}
	gotLogo, _ := io.ReadAll(logoResp.Body)
	_ = logoResp.Body.Close()
	if logoResp.StatusCode != http.StatusOK || logoResp.Header.Get("Content-Type") != "image/png" || logoResp.Header.Get("X-Content-Type-Options") != "nosniff" || !bytes.Equal(gotLogo, pngBytes) {
		t.Fatalf("unexpected public GET logo response: status=%d ct=%q nosniff=%q len=%d", logoResp.StatusCode, logoResp.Header.Get("Content-Type"), logoResp.Header.Get("X-Content-Type-Options"), len(gotLogo))
	}
	st, b = doReq(adminTok, http.MethodPatch, "/settings/institution", map[string]any{"institution_short_name": "UTK2"})
	if st != http.StatusOK {
		t.Fatalf("admin PATCH after logo = %d: %s", st, string(b))
	}
	if err := json.Unmarshal(b, &inst); err != nil || inst.LogoUrl == nil {
		t.Fatalf("expected logo_url preserved after PATCH, got err=%v resp=%+v", err, inst)
	}
	st, _ = doReq(adminTok, http.MethodDelete, "/settings/institution/logo", nil)
	if st != http.StatusNoContent {
		t.Fatalf("DELETE /settings/institution/logo = %d, want 204", st)
	}
	st, _ = doReq("", http.MethodGet, "/settings/institution/logo", nil)
	if st != http.StatusNotFound {
		t.Fatalf("GET /settings/institution/logo after delete = %d, want 404", st)
	}
	st, b = doReq("", http.MethodGet, "/settings/institution", nil)
	var afterDel gen.InstitutionSettings
	if st != http.StatusOK || json.Unmarshal(b, &afterDel) != nil || afterDel.LogoUrl != nil {
		t.Fatalf("expected logo_url=nil after delete, status=%d body=%s", st, string(b))
	}

	// 2. Custom fields POST/GET/PATCH.
	st, b = doReq(adminTok, http.MethodPost, "/settings/custom-fields", map[string]any{
		"entity_type": "student",
		"code":        "origin_city",
		"label":       "Город",
		"field_type":  "text",
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /settings/custom-fields = %d: %s", st, string(b))
	}
	var cf gen.CustomField
	if err := json.Unmarshal(b, &cf); err != nil || cf.Code != "origin_city" {
		t.Fatalf("decode custom field: err=%v resp=%+v", err, cf)
	}
	st, b = doReq(teacherTok, http.MethodGet, "/settings/custom-fields?entity_type=student", nil)
	if st != http.StatusOK {
		t.Fatalf("GET /settings/custom-fields = %d: %s", st, string(b))
	}
	st, b = doReq(adminTok, http.MethodPatch, "/settings/custom-fields/"+cf.Id.String(), map[string]any{"label": "Регион", "is_required": true})
	if st != http.StatusOK {
		t.Fatalf("PATCH /settings/custom-fields/{id} = %d: %s", st, string(b))
	}
	st, b = doReq(adminTok, http.MethodPost, "/settings/custom-fields", map[string]any{
		"entity_type": "study_group",
		"label":       "Hemishe nyzam",
		"field_type":  "boolean",
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /settings/custom-fields (auto code) = %d: %s", st, string(b))
	}
	var cfAuto gen.CustomField
	if err := json.Unmarshal(b, &cfAuto); err != nil || cfAuto.Code == "" {
		t.Fatalf("expected auto-generated code, got err=%v cf=%+v", err, cfAuto)
	}
	st, _ = doReq(adminTok, http.MethodDelete, "/settings/custom-fields/"+cfAuto.Id.String(), nil)
	if st != http.StatusNoContent {
		t.Fatalf("DELETE /settings/custom-fields/{id} = %d, want 204", st)
	}
	st, _ = doReq(adminTok, http.MethodDelete, "/settings/custom-fields/"+cfAuto.Id.String(), nil)
	if st != http.StatusNotFound {
		t.Fatalf("second DELETE /settings/custom-fields/{id} = %d, want 404", st)
	}

	// 3. Role permissions GET/PUT.
	st, b = doReq(adminTok, http.MethodGet, "/settings/role-permissions", nil)
	if st != http.StatusOK {
		t.Fatalf("GET /settings/role-permissions = %d: %s", st, string(b))
	}
	st, b = doReq(adminTok, http.MethodPut, "/settings/role-permissions/teacher", map[string]any{"permissions": []string{"reports:read", "analytics:read"}})
	if st != http.StatusOK {
		t.Fatalf("PUT /settings/role-permissions/teacher = %d: %s", st, string(b))
	}

	// 4. Manage report types GET /report-types/manage & POST /report-types & PATCH /report-types/{id} (including clearing faculty_id).
	st, b = doReq(adminTok, http.MethodPost, "/report-types", map[string]any{
		"code":       "evening_roll",
		"name":       "Вечерняя перекличка",
		"faculty_id": fac.ID,
	})
	if st != http.StatusCreated {
		t.Fatalf("POST /report-types = %d: %s", st, string(b))
	}
	var rt gen.ManageReportType
	if err := json.Unmarshal(b, &rt); err != nil || rt.FacultyId == nil || *rt.FacultyId != fac.ID {
		t.Fatalf("unexpected ManageReportType on create: err=%v resp=%+v", err, rt)
	}
	st, _ = doReq(adminTok, http.MethodGet, "/report-types/manage?include_inactive=true", nil)
	if st != http.StatusOK {
		t.Fatalf("GET /report-types/manage = %d", st)
	}
	st, b = doReq(adminTok, http.MethodPatch, "/report-types/"+rt.Id.String(), map[string]any{"faculty_id": nil, "is_active": false})
	if st != http.StatusOK {
		t.Fatalf("PATCH /report-types/{id} = %d: %s", st, string(b))
	}
	var rtPatched gen.ManageReportType
	if err := json.Unmarshal(b, &rtPatched); err != nil || rtPatched.FacultyId != nil || rtPatched.IsActive {
		t.Fatalf("expected cleared faculty_id and is_active=false, got err=%v resp=%+v", err, rtPatched)
	}

	// Permanent DELETE /report-types/{id}: unused succeeds (204), second attempt is 404, type with reports returns 409.
	st, b = doReq(adminTok, http.MethodDelete, "/report-types/"+rt.Id.String(), nil)
	if st != http.StatusNoContent {
		t.Fatalf("DELETE /report-types/{id} = %d: %s", st, string(b))
	}
	st, _ = doReq(adminTok, http.MethodDelete, "/report-types/"+rt.Id.String(), nil)
	if st != http.StatusNotFound {
		t.Fatalf("second DELETE /report-types/{id} = %d, want 404", st)
	}

	// Create report using morning_lineup (or first report type) and ensure DELETE returns 409.
	var usedTypeID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM report_types LIMIT 1`).Scan(&usedTypeID); err != nil {
		t.Fatalf("select used report_type: %v", err)
	}
	var dummyGrpID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM study_groups LIMIT 1`).Scan(&dummyGrpID); err != nil {
		t.Fatalf("select group: %v", err)
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO reports (report_type_id, group_id, faculty_id, report_date, shift, title, author_id, status)
		VALUES ($1, $2, $3, '2026-12-08', 'morning', '', $4, 'draft')
	`, usedTypeID, dummyGrpID, fac.ID, adminID); err != nil {
		t.Fatalf("insert report for 409 test: %v", err)
	}
	st, _ = doReq(adminTok, http.MethodDelete, "/report-types/"+usedTypeID.String(), nil)
	if st != http.StatusConflict {
		t.Fatalf("DELETE used report_type = %d, want 409", st)
	}

	// 5. Handover POST /users/{id}/handover.
	st, b = doReq(adminTok, http.MethodPost, "/users/"+teacherID.String()+"/handover", map[string]any{
		"new_username":  "t_cfg_new",
		"new_full_name": "New Teacher Config",
		"new_password":  "SecretHandover2026!",
	})
	if st != http.StatusOK {
		t.Fatalf("POST /users/{id}/handover = %d: %s", st, string(b))
	}
	var ho gen.HandoverUserResponse
	if err := json.Unmarshal(b, &ho); err != nil || ho.GroupsTransferred != 1 || ho.DeactivatedUser.IsActive || !ho.NewUser.IsActive {
		t.Fatalf("unexpected handover response: err=%v resp=%+v", err, ho)
	}
}
