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

func TestSecurity_LoginRateLimitSelfPasswordAndIdempotencyUserScope(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	userSvc := users.NewService(users.NewRepo(pool))

	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          userSvc,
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
	handler := httpserver.NewRouter(
		log,
		srv,
		platformauth.OptionalAuth(tm),
		platformauth.EnforcePasswordChange(func(c context.Context, userID string) (bool, error) {
			var required bool
			if qErr := pool.QueryRow(c, `SELECT must_change_password FROM users WHERE id = $1`, userID).Scan(&required); qErr != nil {
				return false, nil
			}
			return required, nil
		}),
		idempotency.Middleware(idempotency.NewPGStore(pool)),
	)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	var facID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('FA', 'Fac A') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert fac: %v", err)
	}
	u1, err := userSvc.Create(ctx, users.CreateInput{
		Username:           "vdean_self",
		FullName:           "Vice Dean Self",
		Role:               platformauth.RoleViceDean,
		FacultyID:          &facID,
		Password:           "InitialPass2026!",
		MustChangePassword: true,
	})
	if err != nil {
		t.Fatalf("create u1: %v", err)
	}
	u2, err := userSvc.Create(ctx, users.CreateInput{
		Username:  "vdean_other",
		FullName:  "Vice Dean Other",
		Role:      platformauth.RoleViceDean,
		FacultyID: &facID,
		Password:  "InitialPass2026!",
	})
	if err != nil {
		t.Fatalf("create u2: %v", err)
	}

	doReq := func(method, path, token, idemKey string, body any) *http.Response {
		var rdr io.Reader
		if body != nil {
			b, mErr := json.Marshal(body)
			if mErr != nil {
				t.Fatalf("marshal: %v", mErr)
			}
			rdr = bytes.NewReader(b)
		}
		req, rErr := http.NewRequestWithContext(ctx, method, ts.URL+"/api/v1"+path, rdr)
		if rErr != nil {
			t.Fatalf("NewRequest: %v", rErr)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if idemKey != "" {
			req.Header.Set("Idempotency-Key", idemKey)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		res, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do: %v", dErr)
		}
		return res
	}

	// 1. Самостоятельная смена пароля для vice_dean (без users:write) -> 204 и сброс must_change_password, даже если передали true.
	fidStr := facID.String()
	tok1, err := tm.IssueAccess(u1.ID.String(), u1.Username, platformauth.RoleViceDean, &fidStr)
	if err != nil {
		t.Fatalf("IssueAccess u1: %v", err)
	}
	tok2, err := tm.IssueAccess(u2.ID.String(), u2.Username, platformauth.RoleViceDean, &fidStr)
	if err != nil {
		t.Fatalf("IssueAccess u2: %v", err)
	}

	res := doReq(http.MethodGet, "/students", tok1, "", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 before password change on /students, got %d", res.StatusCode)
	}
	res = doReq(http.MethodGet, "/me", tok1, "", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /me while must_change_password=true, got %d", res.StatusCode)
	}

	// Попытка сменить свой пароль без current_password или с неверным текущим паролем -> 400.
	res = doReq(http.MethodPost, "/users/"+u1.ID.String()+"/password", tok1, "", map[string]any{
		"new_password": "NewSelfPassword2026!",
	})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("self password change without current_password = %d, want 400", res.StatusCode)
	}
	res = doReq(http.MethodPost, "/users/"+u1.ID.String()+"/password", tok1, "", map[string]any{
		"current_password": "WrongInitialPass!",
		"new_password":     "NewSelfPassword2026!",
	})
	res.Body.Close()
	if res.StatusCode != http.StatusBadRequest {
		t.Fatalf("self password change with wrong current_password = %d, want 400", res.StatusCode)
	}

	// Сначала получим refresh_token через /auth/login, затем сменим пароль с верным current_password
	// и убедимся, что старый refresh_token отозван и /auth/logout работает без Authorization.
	loginRes := doReq(http.MethodPost, "/auth/login", "", "", map[string]any{
		"username":              u1.Username,
		"password":              "InitialPass2026!",
		"include_refresh_token": true,
	})
	var loginPair gen.LoginResponse
	if err := json.NewDecoder(loginRes.Body).Decode(&loginPair); err != nil {
		loginRes.Body.Close()
		t.Fatalf("decode loginPair: %v", err)
	}
	loginRes.Body.Close()
	if loginPair.RefreshToken == nil || *loginPair.RefreshToken == "" {
		t.Fatalf("expected refresh_token on login")
	}

	res = doReq(http.MethodPost, "/users/"+u1.ID.String()+"/password", tok1, "", map[string]any{
		"current_password":     "InitialPass2026!",
		"new_password":         "NewSelfPassword2026!",
		"must_change_password": true,
	})
	res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		t.Fatalf("self password change = %d, want 204", res.StatusCode)
	}

	// Старый refresh_token должен быть отозван после смены пароля.
	refAfterPwd := doReq(http.MethodPost, "/auth/refresh", "", "", map[string]any{
		"refresh_token": *loginPair.RefreshToken,
	})
	refAfterPwd.Body.Close()
	if refAfterPwd.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after password change = %d, want 401", refAfterPwd.StatusCode)
	}

	// Новый вход и выход без заголовка Authorization (имитация истёкшего access-токена).
	loginRes2 := doReq(http.MethodPost, "/auth/login", "", "", map[string]any{
		"username":              u1.Username,
		"password":              "NewSelfPassword2026!",
		"include_refresh_token": true,
	})
	var loginPair2 gen.LoginResponse
	_ = json.NewDecoder(loginRes2.Body).Decode(&loginPair2)
	loginRes2.Body.Close()

	logoutNoAuth := doReq(http.MethodPost, "/auth/logout", "", "", map[string]any{
		"refresh_token": *loginPair2.RefreshToken,
	})
	logoutNoAuth.Body.Close()
	if logoutNoAuth.StatusCode != http.StatusNoContent {
		t.Fatalf("logout without access token = %d, want 204", logoutNoAuth.StatusCode)
	}
	refAfterLogout := doReq(http.MethodPost, "/auth/refresh", "", "", map[string]any{
		"refresh_token": *loginPair2.RefreshToken,
	})
	refAfterLogout.Body.Close()
	if refAfterLogout.StatusCode != http.StatusUnauthorized {
		t.Fatalf("refresh after stateless logout = %d, want 401", refAfterLogout.StatusCode)
	}

	res = doReq(http.MethodGet, "/students", tok1, "", nil)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 on /students after password change, got %d", res.StatusCode)
	}

	res = doReq(http.MethodGet, "/me", tok1, "", nil)
	if res.StatusCode != http.StatusOK {
		rawBody, _ := io.ReadAll(res.Body)
		res.Body.Close()
		t.Fatalf("GET /me = %d body=%s", res.StatusCode, string(rawBody))
	}
	var me gen.MeResponse
	if err := json.NewDecoder(res.Body).Decode(&me); err != nil {
		res.Body.Close()
		t.Fatalf("decode me: %v", err)
	}
	res.Body.Close()
	if me.MustChangePassword == nil || *me.MustChangePassword {
		t.Fatalf("expected must_change_password=false after self change, got %+v", me.MustChangePassword)
	}

	// Чужой пароль без users:write -> 403.
	res = doReq(http.MethodPost, "/users/"+u2.ID.String()+"/password", tok1, "", map[string]any{
		"new_password": "OtherPassword2026!",
	})
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("other password change without perm = %d, want 403", res.StatusCode)
	}

	// 2. Изоляция Idempotency-Key между двумя пользователями через HTTP router.
	sharedKey := uuid.NewString()
	grpRes, err := structure.NewService(pool).CreateStudyGroup(ctx, facID, "SEC-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	payload1 := map[string]any{
		"full_name":           "Студент 1",
		"student_card_number": "SEC-1",
		"group_id":            grpRes.ID,
	}
	r1 := doReq(http.MethodPost, "/students", tok1, sharedKey, payload1)
	r1.Body.Close()
	if r1.StatusCode != http.StatusCreated {
		t.Fatalf("u1 idempotent create = %d, want 201", r1.StatusCode)
	}
	r2 := doReq(http.MethodPost, "/students", tok2, sharedKey, payload1)
	r2.Body.Close()
	if r2.StatusCode != http.StatusConflict {
		t.Fatalf("u2 reusing u1 Idempotency-Key = %d, want 409", r2.StatusCode)
	}

	// 3. Лимит входа 10/мин: 11-я попытка -> 429 с Retry-After (отдельный клиентский IP для изоляции бакета).
	doLoginFromIP := func(ip string) *http.Response {
		b, _ := json.Marshal(map[string]string{
			"username": "nonexistent",
			"password": "WrongPassword123!",
		})
		req, rErr := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/v1/auth/login", bytes.NewReader(b))
		if rErr != nil {
			t.Fatalf("NewRequest login: %v", rErr)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Real-IP", ip)
		res, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do login: %v", dErr)
		}
		return res
	}
	for i := 0; i < 10; i++ {
		lr := doLoginFromIP("203.0.113.55")
		lr.Body.Close()
		if lr.StatusCode != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, lr.StatusCode)
		}
	}
	lr11 := doLoginFromIP("203.0.113.55")
	lr11.Body.Close()
	if lr11.StatusCode != http.StatusTooManyRequests || lr11.Header.Get("Retry-After") == "" {
		t.Fatalf("attempt 11 status=%d Retry-After=%q, want 429 + non-empty header", lr11.StatusCode, lr11.Header.Get("Retry-After"))
	}
}
