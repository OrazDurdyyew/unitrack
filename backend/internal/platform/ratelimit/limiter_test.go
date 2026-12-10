package ratelimit

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestLimiterBlocksAfterThresholdAndResets(t *testing.T) {
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	l := New(2, time.Minute)
	l.now = func() time.Time { return now }

	handler := Middleware(l, ClientIP)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := range 2 {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("запрос %d: ожидался 200, получен %d", i+1, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", nil)
	req.RemoteAddr = "192.0.2.1:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("ожидался 429, получен %d", rec.Code)
	}

	now = now.Add(time.Minute + time.Second)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusOK {
		t.Fatalf("после окна ожидался 200, получен %d", rec2.Code)
	}
}

func TestClientIPBehindTrustedProxyAndAntiSpoofing(t *testing.T) {
	req1 := httptest.NewRequest(http.MethodGet, "/", nil)
	req1.RemoteAddr = "172.18.0.2:44321"
	req1.Header.Set("X-Real-IP", "203.0.113.10")
	if got := ClientIP(req1); got != "203.0.113.10" {
		t.Fatalf("private proxy X-Real-IP = %q, want 203.0.113.10", got)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "127.0.0.1:54321"
	req2.Header.Set("X-Forwarded-For", "203.0.113.11, 127.0.0.1")
	if got := ClientIP(req2); got != "203.0.113.11" {
		t.Fatalf("loopback proxy X-Forwarded-For = %q, want 203.0.113.11", got)
	}

	req3 := httptest.NewRequest(http.MethodGet, "/", nil)
	req3.RemoteAddr = "192.0.2.1:1234"
	req3.Header.Set("X-Real-IP", "198.51.100.5")
	if got := ClientIP(req3); got != "192.0.2.1" {
		t.Fatalf("public peer spoof check = %q, want 192.0.2.1", got)
	}

	req4 := httptest.NewRequest(http.MethodGet, "/", nil)
	req4.RemoteAddr = "172.18.0.2:44321"
	req4.Header.Set("X-Real-IP", "not-an-ip")
	if got := ClientIP(req4); got != "172.18.0.2" {
		t.Fatalf("invalid header fallback = %q, want 172.18.0.2", got)
	}
}
