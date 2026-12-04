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

func TestHTTP_RolloverAcademicYearPermissionsAndSuccess(t *testing.T) {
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

	fac, err := structSvc.CreateFaculty(ctx, "RLH", "Rollover HTTP Fac")
	if err != nil {
		t.Fatalf("create fac: %v", err)
	}
	nextY, err := structSvc.CreateAcademicYear(ctx, "2027/2028", 2027, time.Date(2027, 9, 1, 0, 0, 0, 0, time.UTC), time.Date(2028, 6, 30, 0, 0, 0, 0, time.UTC), false)
	if err != nil {
		t.Fatalf("create year: %v", err)
	}
	if _, err := structSvc.CreateStudyGroup(ctx, fac.ID, "RL-101", 2026, "morning", nil); err != nil {
		t.Fatalf("create group: %v", err)
	}

	var deanID, rectorID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('dean_rl', 'Dean RL', 'h', 'dean', $1) RETURNING id`, fac.ID).Scan(&deanID); err != nil {
		t.Fatalf("insert dean: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, full_name, password_hash, role, faculty_id) VALUES ('rector_rl', 'Rector RL', 'h', 'rector', NULL) RETURNING id`).Scan(&rectorID); err != nil {
		t.Fatalf("insert rector: %v", err)
	}

	facStr := fac.ID.String()
	deanTok, err := tm.IssueAccess(deanID.String(), "dean_rl", platformauth.RoleDean, &facStr)
	if err != nil {
		t.Fatalf("dean token: %v", err)
	}
	rectorTok, err := tm.IssueAccess(rectorID.String(), "rector_rl", platformauth.RoleRector, nil)
	if err != nil {
		t.Fatalf("rector token: %v", err)
	}

	postRollover := func(tok string, yearID uuid.UUID) *http.Response {
		b, mErr := json.Marshal(map[string]any{"academic_year_id": yearID, "max_course": 5})
		if mErr != nil {
			t.Fatalf("marshal: %v", mErr)
		}
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1/academic-years/rollover", bytes.NewReader(b))
		if rErr != nil {
			t.Fatalf("NewRequest: %v", rErr)
		}
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		res, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do: %v", dErr)
		}
		return res
	}

	rDean := postRollover(deanTok, nextY.ID)
	rDean.Body.Close()
	if rDean.StatusCode != http.StatusForbidden {
		t.Fatalf("dean rollover = %d, want 403", rDean.StatusCode)
	}

	rNotFound := postRollover(rectorTok, uuid.New())
	rNotFound.Body.Close()
	if rNotFound.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown year rollover = %d, want 404", rNotFound.StatusCode)
	}

	rOK := postRollover(rectorTok, nextY.ID)
	defer rOK.Body.Close()
	if rOK.StatusCode != http.StatusOK {
		t.Fatalf("rector rollover = %d, want 200", rOK.StatusCode)
	}
	var body gen.RolloverAcademicYearResponse
	if err := json.NewDecoder(rOK.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.AcademicYearId != nextY.ID || body.GroupsPromoted != 1 {
		t.Fatalf("unexpected HTTP rollover body: %+v", body)
	}
}
