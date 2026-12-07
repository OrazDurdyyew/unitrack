package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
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

func TestHTTP_ImportsXLSXTemplatesStudentsGroupsAndUsers(t *testing.T) {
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

	fac, err := structSvc.CreateFaculty(ctx, "IMP", "Import Faculty")
	if err != nil {
		t.Fatalf("create fac: %v", err)
	}
	if _, err := structSvc.CreateDormitory(ctx, "Dorm Imp"); err != nil {
		t.Fatalf("create dorm: %v", err)
	}
	var deanID, viceDeanID, teacherID, rectorID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_imp', 'Dean Imp', 'h', 'dean', $1) RETURNING id`, fac.ID).Scan(&deanID); err != nil {
		t.Fatalf("insert dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('vdean_imp', 'VDean Imp', 'h', 'vice_dean', $1) RETURNING id`, fac.ID).Scan(&viceDeanID); err != nil {
		t.Fatalf("insert vice_dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('teacher_imp', 'Teacher Imp', 'h', 'teacher', $1) RETURNING id`, fac.ID).Scan(&teacherID); err != nil {
		t.Fatalf("insert teacher: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_imp', 'Rector Imp', 'h', 'rector', NULL) RETURNING id`).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}

	facStr := fac.ID.String()
	deanTok, err := tm.IssueAccess(deanID.String(), "dean_imp", platformauth.RoleDean, &facStr)
	if err != nil {
		t.Fatalf("dean token: %v", err)
	}
	viceDeanTok, err := tm.IssueAccess(viceDeanID.String(), "vdean_imp", platformauth.RoleViceDean, &facStr)
	if err != nil {
		t.Fatalf("vice dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_imp", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("rector token: %v", err)
	}

	// 1. All 3 templates return valid .xlsx.
	for _, kind := range []string{"students", "groups", "users"} {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/v1/imports/templates/"+kind, nil)
		if rErr != nil {
			t.Fatalf("new req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+deanTok)
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do req: %v", dErr)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("template %s status = %d", kind, resp.StatusCode)
		}
		if rows, xErr := imports.ReadXLSX(body); xErr != nil || len(rows) < 2 {
			t.Fatalf("invalid xlsx template %s: len=%d err=%v", kind, len(rows), xErr)
		}
	}

	postXLSX := func(tok, path string, rows [][]string) (int, []byte) {
		xlsxBytes, xErr := imports.WriteXLSX("Sheet1", rows)
		if xErr != nil {
			t.Fatalf("WriteXLSX: %v", xErr)
		}
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, fErr := mw.CreateFormFile("file", "import.xlsx")
		if fErr != nil {
			t.Fatalf("CreateFormFile: %v", fErr)
		}
		if _, wErr := fw.Write(xlsxBytes); wErr != nil {
			t.Fatalf("write form: %v", wErr)
		}
		if cErr := mw.Close(); cErr != nil {
			t.Fatalf("close writer: %v", cErr)
		}
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1"+path, &buf)
		if rErr != nil {
			t.Fatalf("new req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do req: %v", dErr)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, b
	}

	// 2. Groups import: vice_dean cannot assign curators; dean rejects non-teacher curator, accepts active teacher curator.
	st, b := postXLSX(viceDeanTok, "/imports/groups/preview", [][]string{
		{"faculty_code", "name", "admission_year", "shift", "curator_username"},
		{"IMP", "IM-099", "2026", "morning", "teacher_imp"},
	})
	if st != http.StatusOK {
		t.Fatalf("vice_dean groups preview = %d: %s", st, string(b))
	}
	var vdPrev gen.ImportPreviewResponse
	if err := json.Unmarshal(b, &vdPrev); err != nil || vdPrev.ValidRows != 0 || len(vdPrev.Errors) != 1 {
		t.Fatalf("expected 0 valid rows when vice_dean assigns curator, got err=%v resp=%+v", err, vdPrev)
	}

	st, b = postXLSX(deanTok, "/imports/groups/preview", [][]string{
		{"faculty_code", "name", "admission_year", "shift", "curator_username"},
		{"IMP", "IM-101", "2026", "morning", "dean_imp"},
		{"IMP", "IM-102", "2026", "morning", "teacher_imp"},
	})
	if st != http.StatusOK {
		t.Fatalf("groups preview = %d: %s", st, string(b))
	}
	var gpPrev gen.ImportPreviewResponse
	if err := json.Unmarshal(b, &gpPrev); err != nil {
		t.Fatalf("decode groups preview: %v", err)
	}
	if gpPrev.ValidRows != 1 || len(gpPrev.Errors) != 1 {
		t.Fatalf("expected 1 valid group & 1 non-teacher curator error, got %+v", gpPrev)
	}

	st, b = postXLSX(deanTok, "/imports/groups/apply", [][]string{
		{"faculty_code", "name", "admission_year", "shift", "curator_username"},
		{"IMP", "IM-102", "2026", "morning", "teacher_imp"},
	})
	if st != http.StatusOK {
		t.Fatalf("groups apply = %d: %s", st, string(b))
	}
	var gpApply gen.ImportApplyResponse
	if err := json.Unmarshal(b, &gpApply); err != nil || gpApply.CreatedCount != 1 {
		t.Fatalf("expected 1 created group, got err=%v resp=%+v", err, gpApply)
	}

	// 3. Students import via xlsx into newly imported IM-102 with Dorm Imp + room 305.
	st, b = postXLSX(deanTok, "/imports/students/apply", [][]string{
		{"full_name", "student_card_number", "group_name", "dormitory_name", "dormitory_room", "phone"},
		{"Saparmyrat Ataýew", "IMP-001", "IM-102", "Dorm Imp", "305", "+99361000999"},
	})
	if st != http.StatusOK {
		t.Fatalf("students apply = %d: %s", st, string(b))
	}
	var stApply gen.ImportApplyResponse
	if err := json.Unmarshal(b, &stApply); err != nil || stApply.CreatedCount != 1 {
		t.Fatalf("expected 1 created student, got err=%v resp=%+v", err, stApply)
	}
	var dormRoom string
	if err := pool.QueryRow(ctx, `SELECT dormitory_room FROM students WHERE student_card_number = 'IMP-001'`).Scan(&dormRoom); err != nil || dormRoom != "305" {
		t.Fatalf("expected room 305 in db, got %q err=%v", dormRoom, err)
	}

	// 4. Users import: dean lacks PermUsersWrite (403); rector cannot import admin (privilege escalation rejected), can import teacher (must_change_password = true).
	st, _ = postXLSX(deanTok, "/imports/users/apply", [][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"new_teacher_imp", "New Teacher", "teacher", "IMP", "Secret2026!!"},
	})
	if st != http.StatusForbidden {
		t.Fatalf("dean users apply = %d, want 403", st)
	}

	st, b = postXLSX(rectorTok, "/imports/users/apply", [][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"bad_admin", "Bad Admin", "admin", "", "Secret2026!!"},
		{"new_teacher_imp", "New Teacher", "teacher", "IMP", "Secret2026!!"},
	})
	if st != http.StatusOK {
		t.Fatalf("users apply = %d: %s", st, string(b))
	}
	var usApply gen.ImportApplyResponse
	if err := json.Unmarshal(b, &usApply); err != nil || usApply.CreatedCount != 1 || len(usApply.Errors) != 1 {
		t.Fatalf("expected 1 created teacher & 1 role error, got err=%v resp=%+v", err, usApply)
	}
	var mustChange bool
	if err := pool.QueryRow(ctx, `SELECT must_change_password FROM users WHERE username = 'new_teacher_imp'`).Scan(&mustChange); err != nil || !mustChange {
		t.Fatalf("expected must_change_password=true, got %v err=%v", mustChange, err)
	}

	// 5. Group-scoped Word (.docx) student import: numbered Word list without card numbers imports into IM-102, and out-of-scope group_id returns 403.
	var im102ID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM study_groups WHERE name = 'IM-102'`).Scan(&im102ID); err != nil {
		t.Fatalf("select IM-102 id: %v", err)
	}
	otherFac, err := structSvc.CreateFaculty(ctx, "OTH", "Other Faculty")
	if err != nil {
		t.Fatalf("create other fac: %v", err)
	}
	otherGroup, err := structSvc.CreateStudyGroup(ctx, otherFac.ID, "OT-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create other group: %v", err)
	}

	var docxBuf bytes.Buffer
	zw := zip.NewWriter(&docxBuf)
	docEntry, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create word/document.xml: %v", err)
	}
	_, _ = docEntry.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:r><w:t>1. Meredow Begenç</w:t></w:r></w:p>
    <w:p><w:r><w:t>2. Durdyýewa Maral</w:t></w:r></w:p>
  </w:body>
</w:document>`))
	_ = zw.Close()

	postDOCXForGroup := func(tok, path string, groupID uuid.UUID) (int, []byte) {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("group_id", groupID.String())
		fw, fErr := mw.CreateFormFile("file", "students.docx")
		if fErr != nil {
			t.Fatalf("CreateFormFile docx: %v", fErr)
		}
		_, _ = fw.Write(docxBuf.Bytes())
		_ = mw.Close()

		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1"+path, &body)
		if rErr != nil {
			t.Fatalf("new docx req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do docx req: %v", dErr)
		}
		rawResp, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, rawResp
	}

	st, _ = postDOCXForGroup(deanTok, "/imports/students/preview", otherGroup.ID)
	if st != http.StatusForbidden {
		t.Fatalf("expected 403 for out-of-scope group_id, got %d", st)
	}

	st, b = postDOCXForGroup(deanTok, "/imports/students/preview", im102ID)
	if st != http.StatusOK {
		t.Fatalf("docx preview = %d: %s", st, string(b))
	}
	var docxPrev gen.ImportPreviewResponse
	if err := json.Unmarshal(b, &docxPrev); err != nil || docxPrev.ValidRows != 2 || len(docxPrev.Errors) != 0 {
		t.Fatalf("expected 2 valid docx rows, got err=%v resp=%+v", err, docxPrev)
	}

	st, b = postDOCXForGroup(deanTok, "/imports/students/apply", im102ID)
	if st != http.StatusOK {
		t.Fatalf("docx apply = %d: %s", st, string(b))
	}
	var docxApply gen.ImportApplyResponse
	if err := json.Unmarshal(b, &docxApply); err != nil || docxApply.CreatedCount != 2 {
		t.Fatalf("expected 2 created students from docx, got err=%v resp=%+v", err, docxApply)
	}
	var autoCardCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM students WHERE group_id = $1 AND student_card_number LIKE 'ST-%'`, im102ID).Scan(&autoCardCount); err != nil || autoCardCount != 2 {
		t.Fatalf("expected 2 auto-generated student cards in IM-102, got %d err=%v", autoCardCount, err)
	}

	// 6. Users import with blank password auto-generates readable temporary password and returns it in created_credentials.
	st, b = postXLSX(rectorTok, "/imports/users/apply", [][]string{
		{"username", "full_name", "role", "faculty_code", "password"},
		{"auto_teacher", "Auto Password Teacher", "teacher", "IMP", ""},
	})
	if st != http.StatusOK {
		t.Fatalf("auto password users apply = %d: %s", st, string(b))
	}
	var autoApply gen.ImportApplyResponse
	if err := json.Unmarshal(b, &autoApply); err != nil || autoApply.CreatedCount != 1 || autoApply.CreatedCredentials == nil || len(*autoApply.CreatedCredentials) != 1 {
		t.Fatalf("expected 1 created credential, got err=%v resp=%+v", err, autoApply)
	}
	cred := (*autoApply.CreatedCredentials)[0]
	if cred.Username != "auto_teacher" || len(cred.TemporaryPassword) < 12 {
		t.Fatalf("unexpected generated credential: %+v", cred)
	}
	_ = teacherID
	_ = rectorID
}
