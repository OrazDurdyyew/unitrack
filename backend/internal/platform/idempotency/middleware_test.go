package idempotency

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
)

type memoryStore struct {
	items map[uuid.UUID]Record
}

func (m *memoryStore) Get(_ context.Context, key uuid.UUID) (Record, error) {
	rec, ok := m.items[key]
	if !ok {
		return Record{}, ErrNotFound
	}
	return rec, nil
}

func (m *memoryStore) Save(_ context.Context, rec Record) error {
	m.items[rec.Key] = rec
	return nil
}

func TestMiddlewareReplaysResponseAndDetectsConflict(t *testing.T) {
	store := &memoryStore{items: make(map[uuid.UUID]Record)}
	calls := 0
	handler := Middleware(store)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))

	key := uuid.NewString()

	req1 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"a":1}`))
	req1.Header.Set(HeaderName, key)
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)

	if rec1.Code != http.StatusCreated || calls != 1 {
		t.Fatalf("первый запрос: code=%d calls=%d", rec1.Code, calls)
	}

	// Повтор с тем же телом возвращает кэш без вызова обработчика.
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"a":1}`))
	req2.Header.Set(HeaderName, key)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)

	if rec2.Code != http.StatusCreated || calls != 1 || rec2.Body.String() != `{"ok":true}` {
		t.Fatalf("повторный запрос: code=%d calls=%d body=%s", rec2.Code, calls, rec2.Body.String())
	}

	// Повтор с другим телом → 409 Conflict.
	req3 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"a":2}`))
	req3.Header.Set(HeaderName, key)
	rec3 := httptest.NewRecorder()
	handler.ServeHTTP(rec3, req3)

	if rec3.Code != http.StatusConflict {
		t.Fatalf("ожидался 409 при конфликте тела, получен %d", rec3.Code)
	}

	// Один и тот же Idempotency-Key и тело от разных пользователей не должны смешиваться (§7).
	keyUsers := uuid.NewString()
	reqU1 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"a":9}`))
	reqU1 = reqU1.WithContext(platformauth.WithClaims(reqU1.Context(), platformauth.Claims{Subject: uuid.NewString()}))
	reqU1.Header.Set(HeaderName, keyUsers)
	recU1 := httptest.NewRecorder()
	handler.ServeHTTP(recU1, reqU1)
	if recU1.Code != http.StatusCreated {
		t.Fatalf("user1 status = %d, want 201", recU1.Code)
	}

	reqU2 := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewBufferString(`{"a":9}`))
	reqU2 = reqU2.WithContext(platformauth.WithClaims(reqU2.Context(), platformauth.Claims{Subject: uuid.NewString()}))
	reqU2.Header.Set(HeaderName, keyUsers)
	recU2 := httptest.NewRecorder()
	handler.ServeHTTP(recU2, reqU2)
	if recU2.Code != http.StatusConflict {
		t.Fatalf("ожидался 409 при использовании ключа другим пользователем, получен %d", recU2.Code)
	}

	// Слишком большое тело (> MaxBodyBytes) отклоняется с 413 до чтения в память без лимита.
	oversize := make([]byte, MaxBodyBytes+16)
	reqBig := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewReader(oversize))
	reqBig.Header.Set(HeaderName, uuid.NewString())
	recBig := httptest.NewRecorder()
	handler.ServeHTTP(recBig, reqBig)
	if recBig.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversize body status = %d, want 413", recBig.Code)
	}
}
