package api_test

import (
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
	"time"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/apk"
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
	syncpkg "github.com/OrazDurdyyew/unitrack/backend/internal/sync"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func TestHTTP_MobileAuthSyncAndAPK(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	tm := platformauth.NewTokenManager("test-secret-32-bytes-minimum-len")
	userRepo := users.NewRepo(pool)
	userSvc := users.NewService(userRepo)
	structSvc := structure.NewService(pool)
	apkSvc := apk.NewService(pool)
	syncSvc := syncpkg.NewService(pool)

	fac, err := structSvc.CreateFaculty(ctx, "MOB", "Mobile Fac")
	if err != nil {
		t.Fatalf("CreateFaculty: %v", err)
	}
	grp, err := structSvc.CreateStudyGroup(ctx, fac.ID, "MB-101", 2026, "morning", nil)
	if err != nil {
		t.Fatalf("CreateStudyGroup: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO students (full_name, student_card_number, group_id, phone) VALUES ('Моб Студент', 'MB-1', $1, '+99365000000')`, grp.ID); err != nil {
		t.Fatalf("insert student: %v", err)
	}

	if _, err := userSvc.Create(ctx, users.CreateInput{
		Username: "mob_admin",
		FullName: "Mobile Admin",
		Role:     platformauth.RoleAdmin,
		Password: "MobilePass#2026",
	}); err != nil {
		t.Fatalf("Create admin: %v", err)
	}
	if _, err := userSvc.Create(ctx, users.CreateInput{
		Username:  "mob_dean",
		FullName:  "Mobile Dean",
		Role:      platformauth.RoleDean,
		FacultyID: &fac.ID,
		Password:  "MobilePass#2026",
	}); err != nil {
		t.Fatalf("Create dean: %v", err)
	}

	srv := api.NewServer(api.Dependencies{
		Health:         health.New("test", pool),
		Auth:           auth.NewService(auth.NewRepo(pool), tm),
		Users:          userSvc,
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
		Sync:           syncSvc,
		APK:            apkSvc,
	})
	handler := httpserver.NewRouter(
		slog.New(slog.NewTextHandler(io.Discard, nil)),
		srv,
		apk.EnforceMinVersion(apkSvc.MinVersionCode),
		platformauth.OptionalAuth(tm),
		idempotency.Middleware(idempotency.NewPGStore(pool)),
	)
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)

	doJSON := func(method, path, token string, payload any) *http.Response {
		var bodyReader io.Reader
		if payload != nil {
			b, mErr := json.Marshal(payload)
			if mErr != nil {
				t.Fatalf("marshal: %v", mErr)
			}
			bodyReader = bytes.NewReader(b)
		}
		req, rErr := http.NewRequestWithContext(ctx, method, ts.URL+httpserver.BasePath+path, bodyReader)
		if rErr != nil {
			t.Fatalf("NewRequest: %v", rErr)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		req.Header.Set("Content-Type", "application/json")
		res, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("Do: %v", dErr)
		}
		return res
	}

	// 1. Мобильный вход, обновление токена через JSON и отзыв при выходе.
	loginRes := doJSON(http.MethodPost, "/auth/login", "", map[string]any{
		"username":              "mob_admin",
		"password":              "MobilePass#2026",
		"include_refresh_token": true,
	})
	defer loginRes.Body.Close()
	if loginRes.StatusCode != http.StatusOK {
		t.Fatalf("mobile login = %d, want 200", loginRes.StatusCode)
	}
	var loginBody gen.LoginResponse
	if err := json.NewDecoder(loginRes.Body).Decode(&loginBody); err != nil {
		t.Fatalf("decode loginBody: %v", err)
	}
	if loginBody.RefreshToken == nil || *loginBody.RefreshToken == "" {
		t.Fatalf("expected refresh_token in response body for mobile")
	}

	refRes := doJSON(http.MethodPost, "/auth/refresh", "", map[string]any{
		"refresh_token": *loginBody.RefreshToken,
	})
	defer refRes.Body.Close()
	if refRes.StatusCode != http.StatusOK {
		t.Fatalf("mobile refresh = %d, want 200", refRes.StatusCode)
	}
	var refBody gen.LoginResponse
	if err := json.NewDecoder(refRes.Body).Decode(&refBody); err != nil {
		t.Fatalf("decode refBody: %v", err)
	}
	if refBody.RefreshToken == nil || *refBody.RefreshToken == *loginBody.RefreshToken {
		t.Fatalf("expected rotated refresh_token")
	}

	// 2. Синхронизация: полный снимок и проверка отсутствия phone.
	syncRes := doJSON(http.MethodGet, "/sync/changes", refBody.AccessToken, nil)
	defer syncRes.Body.Close()
	if syncRes.StatusCode != http.StatusOK {
		t.Fatalf("sync status = %d, want 200", syncRes.StatusCode)
	}
	rawSync, err := io.ReadAll(syncRes.Body)
	if err != nil {
		t.Fatalf("read sync body: %v", err)
	}
	if strings.Contains(string(rawSync), "+99365000000") || strings.Contains(string(rawSync), `"phone"`) {
		t.Fatalf("sync response must not expose student phone numbers: %s", string(rawSync))
	}
	var parsedSync gen.SyncChangesResponse
	if err := json.Unmarshal(rawSync, &parsedSync); err != nil || !parsedSync.FullSync || len(parsedSync.Students) != 1 {
		t.Fatalf("unexpected sync payload: %v %+v", err, parsedSync)
	}

	// Дельта после server_time.
	time.Sleep(10 * time.Millisecond)
	deltaRes := doJSON(http.MethodGet, "/sync/changes?updated_since="+parsedSync.ServerTime.UTC().Format(time.RFC3339Nano), refBody.AccessToken, nil)
	defer deltaRes.Body.Close()
	if deltaRes.StatusCode != http.StatusOK {
		t.Fatalf("delta sync = %d, want 200", deltaRes.StatusCode)
	}
	var parsedDelta gen.SyncChangesResponse
	if err := json.NewDecoder(deltaRes.Body).Decode(&parsedDelta); err != nil || parsedDelta.FullSync || len(parsedDelta.Students) != 0 {
		t.Fatalf("unexpected delta payload: err=%v full=%v students=%d", err, parsedDelta.FullSync, len(parsedDelta.Students))
	}

	// 3. Публикация и скачивание APK + контроль минимальной версии 426.
	deanLogin := doJSON(http.MethodPost, "/auth/login", "", map[string]any{
		"username": "mob_dean",
		"password": "MobilePass#2026",
	})
	defer deanLogin.Body.Close()
	var deanTok gen.LoginResponse
	_ = json.NewDecoder(deanLogin.Body).Decode(&deanTok)

	var mpBuf bytes.Buffer
	mw := multipart.NewWriter(&mpBuf)
	_ = mw.WriteField("platform", "android")
	_ = mw.WriteField("version_code", "20")
	_ = mw.WriteField("version_name", "2.0.0")
	_ = mw.WriteField("min_version_code", "15")
	_ = mw.WriteField("release_notes", "Release 2.0")
	fw, _ := mw.CreateFormFile("file", "unitrack-2.0.0.apk")
	_, _ = fw.Write([]byte("PK-APK-BINARY"))
	_ = mw.Close()

	// Декан без права structure:write получает 403.
	reqDean, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+httpserver.BasePath+"/apk/releases", bytes.NewReader(mpBuf.Bytes()))
	reqDean.Header.Set("Authorization", "Bearer "+deanTok.AccessToken)
	reqDean.Header.Set("Content-Type", mw.FormDataContentType())
	resDean, err := http.DefaultClient.Do(reqDean)
	if err != nil {
		t.Fatalf("dean publish: %v", err)
	}
	resDean.Body.Close()
	if resDean.StatusCode != http.StatusForbidden {
		t.Fatalf("dean publish = %d, want 403", resDean.StatusCode)
	}

	// Декан (curators:assign без users:read) может читать список сотрудников своего факультета.
	deanUsersRes := doJSON(http.MethodGet, "/users", deanTok.AccessToken, nil)
	deanUsersRes.Body.Close()
	if deanUsersRes.StatusCode != http.StatusOK {
		t.Fatalf("dean GET /users = %d, want 200", deanUsersRes.StatusCode)
	}

	reqPub, _ := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+httpserver.BasePath+"/apk/releases", bytes.NewReader(mpBuf.Bytes()))
	reqPub.Header.Set("Authorization", "Bearer "+refBody.AccessToken)
	reqPub.Header.Set("Content-Type", mw.FormDataContentType())
	resPub, err := http.DefaultClient.Do(reqPub)
	if err != nil {
		t.Fatalf("admin publish: %v", err)
	}
	defer resPub.Body.Close()
	if resPub.StatusCode != http.StatusCreated {
		t.Fatalf("admin publish = %d, want 201", resPub.StatusCode)
	}
	var pubBody gen.AppRelease
	if err := json.NewDecoder(resPub.Body).Decode(&pubBody); err != nil {
		t.Fatalf("decode pubBody: %v", err)
	}

	// Устаревший клиент (X-App-Version-Code: 14) получает 426.
	reqOutdated, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+httpserver.BasePath+"/me", nil)
	reqOutdated.Header.Set("Authorization", "Bearer "+refBody.AccessToken)
	reqOutdated.Header.Set(apk.AppVersionHeader, "14")
	resOutdated, err := http.DefaultClient.Do(reqOutdated)
	if err != nil {
		t.Fatalf("outdated me: %v", err)
	}
	resOutdated.Body.Close()
	if resOutdated.StatusCode != http.StatusUpgradeRequired {
		t.Fatalf("outdated status = %d, want 426", resOutdated.StatusCode)
	}

	// Logout через JSON отзывает refresh-токен.
	outRes := doJSON(http.MethodPost, "/auth/logout", refBody.AccessToken, map[string]any{
		"refresh_token": *refBody.RefreshToken,
	})
	outRes.Body.Close()
	if outRes.StatusCode != http.StatusNoContent {
		t.Fatalf("logout = %d, want 204", outRes.StatusCode)
	}
	reuseRes := doJSON(http.MethodPost, "/auth/refresh", "", map[string]any{
		"refresh_token": *refBody.RefreshToken,
	})
	reuseRes.Body.Close()
	if reuseRes.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked refresh status = %d, want 401", reuseRes.StatusCode)
	}
}
