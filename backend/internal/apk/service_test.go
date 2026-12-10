package apk_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/OrazDurdyyew/unitrack/backend/internal/apk"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
)

func TestAPK_PublishLatestDownloadAndMinVersionMiddleware(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := apk.NewService(pool)

	if _, err := svc.Latest(ctx, "android"); !errors.Is(err, apk.ErrNotFound) {
		t.Fatalf("expected ErrNotFound before releases, got %v", err)
	}

	rel, err := svc.Publish(ctx, apk.PublishInput{
		Platform:       "android",
		VersionCode:    12,
		VersionName:    "1.2.0",
		MinVersionCode: 10,
		ReleaseNotes:   "Офлайн-синхронизация",
		FileName:       "unitrack-1.2.0.apk",
		FileData:       []byte("fake-apk-binary-content"),
	})
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if rel.SHA256 == "" || rel.FileSizeBytes != len("fake-apk-binary-content") || rel.DownloadURL == "" {
		t.Fatalf("unexpected release metadata: %+v", rel)
	}

	if _, err := svc.Publish(ctx, apk.PublishInput{
		Platform:    "android",
		VersionCode: 12,
		VersionName: "1.2.0-dup",
		DownloadURL: "https://example.com/app.apk",
	}); !errors.Is(err, apk.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate version_code, got %v", err)
	}

	latest, err := svc.Latest(ctx, "android")
	if err != nil || latest.ID != rel.ID || latest.MinVersionCode != 10 {
		t.Fatalf("Latest: got %+v err=%v", latest, err)
	}

	dl, err := svc.Download(ctx, rel.ID)
	if err != nil || dl.FileName != "unitrack-1.2.0.apk" || string(dl.Data) != "fake-apk-binary-content" {
		t.Fatalf("Download: got name=%s len=%d err=%v", dl.FileName, len(dl.Data), err)
	}

	mw := apk.EnforceMinVersion(svc.MinVersionCode)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Устаревший клиент получает 426 Upgrade Required.
	reqOld := httptest.NewRequest(http.MethodGet, httpserver.BasePath+"/me", nil)
	reqOld.Header.Set(apk.AppVersionHeader, "9")
	recOld := httptest.NewRecorder()
	mw.ServeHTTP(recOld, reqOld)
	if recOld.Code != http.StatusUpgradeRequired {
		t.Fatalf("old version status = %d, want 426", recOld.Code)
	}

	// /apk/latest пропускается даже для устаревшего клиента, чтобы он мог обновиться.
	reqApk := httptest.NewRequest(http.MethodGet, httpserver.BasePath+"/apk/latest", nil)
	reqApk.Header.Set(apk.AppVersionHeader, "9")
	recApk := httptest.NewRecorder()
	mw.ServeHTTP(recApk, reqApk)
	if recApk.Code != http.StatusOK {
		t.Fatalf("/apk/latest status = %d, want 200", recApk.Code)
	}

	// Актуальный клиент получает 200.
	reqOK := httptest.NewRequest(http.MethodGet, httpserver.BasePath+"/me", nil)
	reqOK.Header.Set(apk.AppVersionHeader, "10")
	recOK := httptest.NewRecorder()
	mw.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("current version status = %d, want 200", recOK.Code)
	}
}
