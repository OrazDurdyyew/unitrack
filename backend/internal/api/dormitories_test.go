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

func TestHTTP_DormitoriesUpdateToggleAndDelete(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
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

	fac, err := structSvc.CreateFaculty(ctx, "DRT", "Dorm Test Fac")
	if err != nil {
		t.Fatalf("create fac: %v", err)
	}
	grp, err := structSvc.CreateStudyGroup(ctx, fac.ID, "DT-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}

	var deanID, rectorID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_dr', 'Dean DR', 'h', 'dean', $1) RETURNING id`, fac.ID).Scan(&deanID); err != nil {
		t.Fatalf("insert dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_dr', 'Rector DR', 'h', 'rector', NULL) RETURNING id`).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}
	facStr := fac.ID.String()
	deanTok, err := tm.IssueAccess(deanID.String(), "dean_dr", platformauth.RoleDean, &facStr)
	if err != nil {
		t.Fatalf("dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_dr", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("rector token: %v", err)
	}

	dormEmpty, err := structSvc.CreateDormitory(ctx, "Dorm Empty")
	if err != nil {
		t.Fatalf("create empty dorm: %v", err)
	}
	dormUsed, err := structSvc.CreateDormitory(ctx, "Dorm Used")
	if err != nil {
		t.Fatalf("create used dorm: %v", err)
	}
	if _, err := studentSvc.Create(ctx, students.CreateInput{
		FullName:          "Dorm Student",
		StudentCardNumber: "DORM-001",
		GroupID:           grp.ID,
		DormitoryID:       &dormUsed.ID,
	}); err != nil {
		t.Fatalf("create student in dorm: %v", err)
	}

	doJSON := func(method, path, tok string, payload any) (int, []byte) {
		var bodyReader io.Reader
		if payload != nil {
			b, mErr := json.Marshal(payload)
			if mErr != nil {
				t.Fatalf("marshal: %v", mErr)
			}
			bodyReader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequestWithContext(ctx, method, ts.URL+"/api/v1"+path, bodyReader)
		if rErr != nil {
			t.Fatalf("NewRequest: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		if payload != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do: %v", dErr)
		}
		raw, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode, raw
	}

	// 1. Dean lacks PermStructureWrite -> 403 on PATCH and DELETE.
	st, _ := doJSON(http.MethodPatch, "/dormitories/"+dormEmpty.ID.String(), deanTok, map[string]any{"name": "Hack"})
	if st != http.StatusForbidden {
		t.Fatalf("dean PATCH status = %d, want 403", st)
	}
	st, _ = doJSON(http.MethodDelete, "/dormitories/"+dormEmpty.ID.String(), deanTok, nil)
	if st != http.StatusForbidden {
		t.Fatalf("dean DELETE status = %d, want 403", st)
	}

	// 2. PATCH validates name length -> 400; duplicate name -> 409; valid rename + deactivate -> 200.
	st, _ = doJSON(http.MethodPatch, "/dormitories/"+dormEmpty.ID.String(), rectorTok, map[string]any{"name": "A"})
	if st != http.StatusBadRequest {
		t.Fatalf("short name PATCH status = %d, want 400", st)
	}
	st, _ = doJSON(http.MethodPatch, "/dormitories/"+dormEmpty.ID.String(), rectorTok, map[string]any{"name": "Dorm Used"})
	if st != http.StatusConflict {
		t.Fatalf("duplicate name PATCH status = %d, want 409", st)
	}
	st, raw := doJSON(http.MethodPatch, "/dormitories/"+dormEmpty.ID.String(), rectorTok, map[string]any{
		"name":      "Dorm Renamed",
		"is_active": false,
	})
	if st != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200: %s", st, string(raw))
	}
	var updated gen.Dormitory
	if err := json.Unmarshal(raw, &updated); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if updated.Name != "Dorm Renamed" || updated.IsActive {
		t.Fatalf("unexpected updated dorm: %+v", updated)
	}

	// 3. DELETE dormitory with assigned student -> 409.
	st, _ = doJSON(http.MethodDelete, "/dormitories/"+dormUsed.ID.String(), rectorTok, nil)
	if st != http.StatusConflict {
		t.Fatalf("delete in-use dorm status = %d, want 409", st)
	}

	// 4. DELETE unknown dormitory -> 404.
	st, _ = doJSON(http.MethodDelete, "/dormitories/"+uuid.New().String(), rectorTok, nil)
	if st != http.StatusNotFound {
		t.Fatalf("delete unknown dorm status = %d, want 404", st)
	}

	// 5. DELETE empty dormitory -> 204 and absent from GET /dormitories.
	st, _ = doJSON(http.MethodDelete, "/dormitories/"+dormEmpty.ID.String(), rectorTok, nil)
	if st != http.StatusNoContent {
		t.Fatalf("delete empty dorm status = %d, want 204", st)
	}
	st, raw = doJSON(http.MethodGet, "/dormitories", rectorTok, nil)
	if st != http.StatusOK {
		t.Fatalf("GET dormitories status = %d, want 200", st)
	}
	var listResp struct {
		Items []gen.Dormitory `json:"items"`
	}
	if err := json.Unmarshal(raw, &listResp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	for _, d := range listResp.Items {
		if d.Id == dormEmpty.ID {
			t.Fatalf("deleted dormitory %s still present", dormEmpty.ID)
		}
	}

	// 6. Institution and faculty dormitory_check_mode configuration.
	st, raw = doJSON(http.MethodPatch, "/settings/institution", rectorTok, map[string]any{
		"dormitory_check_mode": "by_room",
	})
	if st != http.StatusOK {
		t.Fatalf("institution PATCH mode status = %d, want 200: %s", st, string(raw))
	}
	if !bytes.Contains(raw, []byte(`"dormitory_check_mode":"by_room"`)) {
		t.Fatalf("expected dormitory_check_mode=by_room in institution response: %s", string(raw))
	}

	st, raw = doJSON(http.MethodPatch, "/faculties/"+fac.ID.String(), rectorTok, map[string]any{
		"dormitory_check_mode": "by_room",
	})
	if st != http.StatusOK {
		t.Fatalf("faculty PATCH mode status = %d, want 200: %s", st, string(raw))
	}
	var updatedFac gen.Faculty
	if err := json.Unmarshal(raw, &updatedFac); err != nil {
		t.Fatalf("unmarshal faculty: %v", err)
	}
	if updatedFac.DormitoryCheckMode == nil || *updatedFac.DormitoryCheckMode != "by_room" {
		t.Fatalf("expected faculty dormitory_check_mode=by_room, got %+v", updatedFac.DormitoryCheckMode)
	}
	st, raw = doJSON(http.MethodPatch, "/faculties/"+fac.ID.String(), rectorTok, map[string]any{
		"dormitory_check_mode": nil,
	})
	if st != http.StatusOK {
		t.Fatalf("faculty clear mode status = %d, want 200: %s", st, string(raw))
	}
	var clearedFac gen.Faculty
	if err := json.Unmarshal(raw, &clearedFac); err != nil {
		t.Fatalf("unmarshal cleared faculty: %v", err)
	}
	if clearedFac.DormitoryCheckMode != nil {
		t.Fatalf("expected nil faculty dormitory_check_mode after clear, got %v", *clearedFac.DormitoryCheckMode)
	}

	// 7. Transfer all students from dormUsed -> targetDorm, then dormUsed can be deleted, then unassign all from targetDorm.
	targetDorm, err := structSvc.CreateDormitory(ctx, "Dorm Target")
	if err != nil {
		t.Fatalf("create target dorm: %v", err)
	}
	st, raw = doJSON(http.MethodPost, "/dormitories/"+dormUsed.ID.String()+"/transfer-students", rectorTok, map[string]any{
		"target_dormitory_id": targetDorm.ID,
		"clear_room":          false,
	})
	if st != http.StatusOK {
		t.Fatalf("transfer to targetDorm status = %d, want 200: %s", st, string(raw))
	}
	var trResp gen.TransferDormitoryStudentsResponse
	if err := json.Unmarshal(raw, &trResp); err != nil || trResp.MovedCount != 1 {
		t.Fatalf("expected moved_count=1, got err=%v resp=%+v", err, trResp)
	}
	st, _ = doJSON(http.MethodDelete, "/dormitories/"+dormUsed.ID.String(), rectorTok, nil)
	if st != http.StatusNoContent {
		t.Fatalf("delete emptied dormUsed status = %d, want 204", st)
	}

	st, raw = doJSON(http.MethodPost, "/dormitories/"+targetDorm.ID.String()+"/transfer-students", rectorTok, map[string]any{
		"target_dormitory_id": nil,
	})
	if st != http.StatusOK {
		t.Fatalf("unassign transfer status = %d, want 200: %s", st, string(raw))
	}
	var unassignedDormID *uuid.UUID
	var unassignedRoom *string
	if err := pool.QueryRow(ctx, `SELECT dormitory_id, dormitory_room FROM students WHERE student_card_number = 'DORM-001'`).Scan(&unassignedDormID, &unassignedRoom); err != nil {
		t.Fatalf("query unassigned student: %v", err)
	}
	if unassignedDormID != nil || unassignedRoom != nil {
		t.Fatalf("expected nil dorm & room after unassign, got dorm=%v room=%v", unassignedDormID, unassignedRoom)
	}
}
