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

func TestHTTP_AcademicYearsUpdateSwitchDeleteAndValidation(t *testing.T) {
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

	fac, err := structSvc.CreateFaculty(ctx, "AYT", "AcademicYear Fac")
	if err != nil {
		t.Fatalf("create fac: %v", err)
	}
	var deanID, rectorID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_ay', 'Dean AY', 'h', 'dean', $1) RETURNING id`, fac.ID).Scan(&deanID); err != nil {
		t.Fatalf("insert dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_ay', 'Rector AY', 'h', 'rector', NULL) RETURNING id`).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}
	facStr := fac.ID.String()
	deanTok, err := tm.IssueAccess(deanID.String(), "dean_ay", platformauth.RoleDean, &facStr)
	if err != nil {
		t.Fatalf("dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_ay", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("rector token: %v", err)
	}

	y1, err := structSvc.CreateAcademicYear(ctx, "test2026", 2026, time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 6, 30, 0, 0, 0, 0, time.UTC), true)
	if err != nil {
		t.Fatalf("create y1: %v", err)
	}
	y2, err := structSvc.CreateAcademicYear(ctx, "2027/2028", 2027, time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create y2: %v", err)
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

	// 1. Invalid date range (ends_at <= starts_at) on POST -> 400.
	st, _ := doJSON(http.MethodPost, "/academic-years", rectorTok, map[string]any{
		"name":       "bad2025",
		"start_year": 2025,
		"starts_at":  "2025-09-01",
		"ends_at":    "2025-08-31",
	})
	if st != http.StatusBadRequest {
		t.Fatalf("invalid dates POST status = %d, want 400", st)
	}

	// 2. Dean lacks PermCalendarWrite on PATCH & DELETE -> 403.
	st, _ = doJSON(http.MethodPatch, "/academic-years/"+y1.ID.String(), deanTok, map[string]any{"name": "hacked"})
	if st != http.StatusForbidden {
		t.Fatalf("dean PATCH status = %d, want 403", st)
	}
	st, _ = doJSON(http.MethodDelete, "/academic-years/"+y2.ID.String(), deanTok, nil)
	if st != http.StatusForbidden {
		t.Fatalf("dean DELETE status = %d, want 403", st)
	}

	// 3. Cannot delete the current academic year -> 409.
	st, _ = doJSON(http.MethodDelete, "/academic-years/"+y1.ID.String(), rectorTok, nil)
	if st != http.StatusConflict {
		t.Fatalf("delete current year status = %d, want 409", st)
	}

	// 4. PATCH updates name, start_year, dates, and switches is_current -> 200.
	st, raw := doJSON(http.MethodPatch, "/academic-years/"+y2.ID.String(), rectorTok, map[string]any{
		"name":       "2027/2028 Updated",
		"start_year": 2028,
		"starts_at":  "2028-09-01",
		"ends_at":    "2029-06-25",
		"is_current": true,
	})
	if st != http.StatusOK {
		t.Fatalf("PATCH status = %d, want 200: %s", st, string(raw))
	}
	var updated gen.AcademicYear
	if err := json.Unmarshal(raw, &updated); err != nil {
		t.Fatalf("unmarshal updated: %v", err)
	}
	if updated.Name != "2027/2028 Updated" || updated.StartYear != 2028 || !updated.IsCurrent {
		t.Fatalf("unexpected updated year: %+v", updated)
	}

	// 5. Former current year (y1) is now non-current and can be deleted -> 204.
	st, _ = doJSON(http.MethodDelete, "/academic-years/"+y1.ID.String(), rectorTok, nil)
	if st != http.StatusNoContent {
		t.Fatalf("delete non-current year status = %d, want 204", st)
	}

	// 6. Verify deleted year is gone from GET /academic-years.
	st, raw = doJSON(http.MethodGet, "/academic-years", rectorTok, nil)
	if st != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", st)
	}
	var listResp struct {
		Items []gen.AcademicYear `json:"items"`
	}
	if err := json.Unmarshal(raw, &listResp); err != nil {
		t.Fatalf("unmarshal list: %v", err)
	}
	for _, item := range listResp.Items {
		if item.Id == y1.ID {
			t.Fatalf("deleted academic year %s still present", y1.ID)
		}
	}
}
