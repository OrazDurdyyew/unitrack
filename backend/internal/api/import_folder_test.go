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

func buildMinimalDOCX(t *testing.T, paragraphs []string) []byte {
	t.Helper()
	var xmlBuf strings.Builder
	xmlBuf.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	xmlBuf.WriteString(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	for _, p := range paragraphs {
		xmlBuf.WriteString(`<w:p><w:r><w:t>`)
		xmlBuf.WriteString(p)
		xmlBuf.WriteString(`</w:t></w:r></w:p>`)
	}
	xmlBuf.WriteString(`</w:body></w:document>`)

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("zip create document.xml: %v", err)
	}
	if _, err := io.WriteString(w, xmlBuf.String()); err != nil {
		t.Fatalf("zip write document.xml: %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	return out.Bytes()
}

func TestHTTP_FolderImportExcelAndWordDormitoryUpsert(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	t.Cleanup(platformauth.ClearRolePermissionsOverrides)

	structSvc := structure.NewService(pool)
	studentSvc := students.NewService(pool)
	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          users.NewService(users.NewRepo(pool)),
		Structure:      structSvc,
		Students:       studentSvc,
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

	fac, err := structSvc.CreateFaculty(ctx, "ITF", "IT Faculty")
	if err != nil {
		t.Fatalf("create faculty: %v", err)
	}
	grp, err := structSvc.CreateStudyGroup(ctx, fac.ID, "YK-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	dorm, err := structSvc.CreateDormitory(ctx, "Ýatakhana №1")
	if err != nil {
		t.Fatalf("create dormitory: %v", err)
	}
	existing, err := studentSvc.Create(ctx, students.CreateInput{
		FullName:          "Amanow Myrat",
		StudentCardNumber: "ST-2026-001",
		GroupID:           grp.ID,
	})
	if err != nil {
		t.Fatalf("create existing student: %v", err)
	}

	var adminID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('adm_imp', 'Admin Import', 'h', 'admin', NULL) RETURNING id`).Scan(&adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	adminTok, err := tm.IssueAccess(adminID.String(), "adm_imp", platformauth.RoleAdmin, nil)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}

	xlsxRoom204, err := imports.WriteXLSX("Sheet1", [][]string{
		{"F.A.A."},
		{"Amanow Myrat"},
	})
	if err != nil {
		t.Fatalf("WriteXLSX: %v", err)
	}
	docxGroupYK101 := buildMinimalDOCX(t, []string{
		"1. Berdiýew Serdar",
	})

	buildMultipart := func() (string, []byte) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("dormitory_id", dorm.ID.String())

		files := []struct {
			name    string
			relPath string
			data    []byte
		}{
			{"Otag 204.xlsx", "Yatakhana/Otag 204.xlsx", xlsxRoom204},
			{"YK-101.docx", "Yatakhana/YK-101.docx", docxGroupYK101},
			{"~$temp.docx", "Yatakhana/~$temp.docx", []byte("not-a-zip")},
		}
		for _, f := range files {
			_ = mw.WriteField("file_path", f.relPath)
			fw, fErr := mw.CreateFormFile("file", f.name)
			if fErr != nil {
				t.Fatalf("CreateFormFile: %v", fErr)
			}
			if _, wErr := fw.Write(f.data); wErr != nil {
				t.Fatalf("write file: %v", wErr)
			}
		}
		_ = mw.Close()
		return mw.FormDataContentType(), buf.Bytes()
	}

	sendImport := func(endpoint string) (int, []byte) {
		ct, body := buildMultipart()
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1"+endpoint, bytes.NewReader(body))
		if rErr != nil {
			t.Fatalf("new req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("Content-Type", ct)
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do req: %v", dErr)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, b
	}

	status, rawPrev := sendImport("/imports/students/preview")
	if status != http.StatusOK {
		t.Fatalf("preview status %d, body: %s", status, string(rawPrev))
	}
	var prev gen.ImportPreviewResponse
	if err := json.Unmarshal(rawPrev, &prev); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	if prev.TotalRows != 2 || prev.ValidRows != 2 || prev.UpdateRows == nil || *prev.UpdateRows != 1 || prev.FilesProcessed == nil || *prev.FilesProcessed != 2 {
		t.Fatalf("unexpected preview response: %+v (%s)", prev, string(rawPrev))
	}

	status, rawApply := sendImport("/imports/students/apply")
	if status != http.StatusOK {
		t.Fatalf("apply status %d, body: %s", status, string(rawApply))
	}
	var applyRes gen.ImportApplyResponse
	if err := json.Unmarshal(rawApply, &applyRes); err != nil {
		t.Fatalf("unmarshal apply: %v", err)
	}
	if applyRes.CreatedCount != 1 || applyRes.UpdatedCount == nil || *applyRes.UpdatedCount != 1 || applyRes.SkippedCount != 0 {
		t.Fatalf("unexpected apply response: %+v (%s)", applyRes, string(rawApply))
	}

	updatedExisting, err := studentSvc.Get(ctx, existing.ID)
	if err != nil {
		t.Fatalf("get updated student: %v", err)
	}
	if updatedExisting.DormitoryID == nil || *updatedExisting.DormitoryID != dorm.ID {
		t.Fatalf("expected DormitoryID=%s, got %v", dorm.ID, updatedExisting.DormitoryID)
	}
	if updatedExisting.DormitoryRoom == nil || *updatedExisting.DormitoryRoom != "204" {
		t.Fatalf("expected DormitoryRoom=204, got %v", updatedExisting.DormitoryRoom)
	}

	allInGroup, err := studentSvc.ListAllByScope(ctx, nil, []uuid.UUID{grp.ID}, true)
	if err != nil || len(allInGroup) != 2 {
		t.Fatalf("expected 2 students in group, got len=%d err=%v", len(allInGroup), err)
	}
	foundNew := false
	for _, st := range allInGroup {
		if st.FullName == "Berdiýew Serdar" {
			foundNew = true
			if st.DormitoryID == nil || *st.DormitoryID != dorm.ID {
				t.Fatalf("new student should be assigned to dorm %s, got %v", dorm.ID, st.DormitoryID)
			}
		}
	}
	if !foundNew {
		t.Fatalf("expected Berdiýew Serdar to be created, got %+v", allInGroup)
	}

	// Проверяем загрузку папки из отдельных личных файлов .docx студентов (как Maglumatnama) с group_id.
	var dossierBuf bytes.Buffer
	dmw := multipart.NewWriter(&dossierBuf)
	_ = dmw.WriteField("group_id", grp.ID.String())
	dossierFiles := []struct {
		name string
		data []byte
	}{
		{"Agahanowa_Narmina_Eldarowna.docx", buildMinimalDOCX(t, []string{"MAGLUMATNAMA", "Doglan senesi: 12.03.2005"})},
		{"Aripjanowa_Çynar_Aripjan_gyzy.docx", buildMinimalDOCX(t, []string{"Şahsy maglumat"})},
	}
	for _, df := range dossierFiles {
		_ = dmw.WriteField("file_path", "Talyplar/"+df.name)
		fw, fErr := dmw.CreateFormFile("file", df.name)
		if fErr != nil {
			t.Fatalf("CreateFormFile dossier: %v", fErr)
		}
		if _, wErr := fw.Write(df.data); wErr != nil {
			t.Fatalf("write dossier file: %v", wErr)
		}
	}
	_ = dmw.Close()

	sendDossier := func(endpoint string) (int, []byte) {
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1"+endpoint, bytes.NewReader(dossierBuf.Bytes()))
		if rErr != nil {
			t.Fatalf("new dossier req: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+adminTok)
		req.Header.Set("Content-Type", dmw.FormDataContentType())
		resp, dErr := ts.Client().Do(req)
		if dErr != nil {
			t.Fatalf("do dossier req: %v", dErr)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, b
	}

	pCode, pRaw := sendDossier("/imports/students/preview")
	if pCode != http.StatusOK {
		t.Fatalf("dossier preview = %d: %s", pCode, string(pRaw))
	}
	var dossierPrev gen.ImportPreviewResponse
	if err := json.Unmarshal(pRaw, &dossierPrev); err != nil {
		t.Fatalf("unmarshal dossier preview: %v", err)
	}
	if dossierPrev.TotalRows != 2 || dossierPrev.ValidRows != 2 || len(dossierPrev.Errors) != 0 {
		t.Fatalf("unexpected dossier preview: %+v", dossierPrev)
	}

	aCode, aRaw := sendDossier("/imports/students/apply")
	if aCode != http.StatusOK {
		t.Fatalf("dossier apply = %d: %s", aCode, string(aRaw))
	}
	var dossierApply gen.ImportApplyResponse
	if err := json.Unmarshal(aRaw, &dossierApply); err != nil {
		t.Fatalf("unmarshal dossier apply: %v", err)
	}
	if dossierApply.CreatedCount != 2 || dossierApply.SkippedCount != 0 {
		t.Fatalf("unexpected dossier apply: %+v", dossierApply)
	}

	afterDossier, err := studentSvc.ListAllByScope(ctx, nil, []uuid.UUID{grp.ID}, true)
	if err != nil || len(afterDossier) != 4 {
		t.Fatalf("expected 4 students after dossier import, got %d err=%v", len(afterDossier), err)
	}
	foundNames := map[string]bool{}
	for _, st := range afterDossier {
		foundNames[st.FullName] = true
	}
	if !foundNames["Agahanowa Narmina Eldarowna"] || !foundNames["Aripjanowa Çynar Aripjan gyzy"] {
		t.Fatalf("expected clean dossier names in DB, got %+v", foundNames)
	}
}
