package auth

import (
	"errors"
	"testing"
	"time"
)

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("strong-password-123")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}

	ok, err := VerifyPassword("strong-password-123", hash)
	if err != nil || !ok {
		t.Fatalf("ожидалось совпадение пароля, ok=%v, err=%v", ok, err)
	}

	ok, err = VerifyPassword("wrong-password", hash)
	if err != nil || ok {
		t.Fatalf("ожидалось несовпадение пароля, ok=%v, err=%v", ok, err)
	}
}

func TestTokenManagerIssueAndVerify(t *testing.T) {
	now := time.Date(2026, 11, 9, 10, 0, 0, 0, time.UTC)
	tm := NewTokenManager("test-secret-key-at-least-32-bytes")
	tm.now = func() time.Time { return now }

	faculty := "00000000-0000-0000-0000-000000000010"
	token, err := tm.IssueAccess("user-1", "dean", RoleDean, &faculty)
	if err != nil {
		t.Fatalf("IssueAccess: %v", err)
	}

	claims, err := tm.VerifyAccess(token)
	if err != nil {
		t.Fatalf("VerifyAccess: %v", err)
	}
	if claims.Subject != "user-1" || claims.Role != RoleDean || claims.FacultyID == nil || *claims.FacultyID != faculty {
		t.Fatalf("неожиданные claims: %+v", claims)
	}

	tm.now = func() time.Time { return now.Add(AccessTokenTTL + time.Second) }
	if _, err := tm.VerifyAccess(token); !errors.Is(err, ErrExpiredToken) {
		t.Fatalf("ожидалась ErrExpiredToken, получено: %v", err)
	}
}

func TestPermissionsMatrix(t *testing.T) {
	if !HasPermission(RoleRector, PermUsersWrite) {
		t.Fatal("ректор должен иметь право users:write")
	}
	if HasPermission(RoleDean, PermUsersWrite) {
		t.Fatal("декан не должен иметь право users:write")
	}
	if !HasPermission(RoleDean, PermReportsApproveDean) {
		t.Fatal("декан должен иметь право reports:approve_dean")
	}
	if HasPermission(RoleTeacher, PermReportsCreate) {
		t.Fatal("преподаватель-куратор работает только на чтение")
	}
	if !HasPermission(RoleSuperAdmin, PermAdminsManage) || !CanManageRole(RoleSuperAdmin, RoleAdmin) {
		t.Fatal("super_admin должен управлять ролью admin")
	}
	if HasPermission(RoleAdmin, PermAdminsManage) || CanManageRole(RoleAdmin, RoleAdmin) || CanManageRole(RoleAdmin, RoleSuperAdmin) {
		t.Fatal("admin не должен управлять другими admin или super_admin")
	}
}
