package auth_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/OrazDurdyyew/unitrack/backend/internal/auth"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func TestAuth_LoginRefreshReuseDeactivatedAndLogout(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()

	userSvc := users.NewService(users.NewRepo(pool))
	created, err := userSvc.Create(ctx, users.CreateInput{
		Username:           "rector_test",
		FullName:           "Rector Test",
		Role:               platformauth.RoleRector,
		Password:           "SecretPass2026!",
		MustChangePassword: true,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	tm := platformauth.NewTokenManager("test-secret-32-chars-minimum-len!")
	svc := auth.NewService(auth.NewRepo(pool), tm)

	if _, err := svc.Login(ctx, "rector_test", "WrongPass2026!"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials on wrong password, got %v", err)
	}

	pair1, err := svc.Login(ctx, "rector_test", "SecretPass2026!")
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	if pair1.AccessToken == "" || pair1.RefreshToken == "" {
		t.Fatalf("expected non-empty token pair")
	}

	me, err := svc.Me(ctx, created.ID)
	if err != nil {
		t.Fatalf("Me: %v", err)
	}
	if me.Role != platformauth.RoleRector || !me.MustChangePassword || len(me.Permissions) == 0 {
		t.Fatalf("unexpected Me: %+v", me)
	}

	// Ротация refresh токена.
	pair2, err := svc.Refresh(ctx, pair1.RefreshToken)
	if err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if pair2.RefreshToken == pair1.RefreshToken {
		t.Fatalf("expected rotated refresh token")
	}

	// Повторное использование старого refresh отзывает всё семейство (§8).
	if _, err := svc.Refresh(ctx, pair1.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("expected ErrInvalidRefresh on reuse, got %v", err)
	}
	if _, err := svc.Refresh(ctx, pair2.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("expected family revocation on pair2 after reuse, got %v", err)
	}

	// Новый вход + logout.
	pair3, err := svc.Login(ctx, "rector_test", "SecretPass2026!")
	if err != nil {
		t.Fatalf("Login 2: %v", err)
	}
	if err := svc.Logout(ctx, pair3.RefreshToken); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	if _, err := svc.Refresh(ctx, pair3.RefreshToken); !errors.Is(err, auth.ErrInvalidRefresh) {
		t.Fatalf("expected ErrInvalidRefresh after logout, got %v", err)
	}

	// Деактивированный пользователь не может войти.
	inactive := false
	if _, err := userSvc.Update(ctx, created.ID, users.UpdateInput{IsActive: &inactive}); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	if _, err := svc.Login(ctx, "rector_test", "SecretPass2026!"); !errors.Is(err, auth.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for deactivated user, got %v", err)
	}

	// Параллельная ротация одного refresh-токена: максимум 1 успех, при повторе семейство отзывается.
	var facID string
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('RAC', 'Race Fac') RETURNING id::text`).Scan(&facID); err != nil {
		t.Fatalf("insert fac: %v", err)
	}
	var raceUID string
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (username, full_name, password_hash, role, faculty_id)
		VALUES ('race_vdean', 'Race ViceDean', (SELECT password_hash FROM users WHERE id = $1), 'vice_dean', $2::uuid)
		RETURNING id::text
	`, created.ID, facID).Scan(&raceUID); err != nil || raceUID == "" {
		t.Fatalf("insert race user: %v", err)
	}
	racePair, err := svc.Login(ctx, "race_vdean", "SecretPass2026!")
	if err != nil {
		t.Fatalf("race Login: %v", err)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, rErr := svc.Refresh(ctx, racePair.RefreshToken); rErr == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes > 1 {
		t.Fatalf("concurrent Refresh allowed %d successes, want <= 1", successes)
	}
}
