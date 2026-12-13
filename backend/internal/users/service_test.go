package users_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func TestUsers_ValidationLastAdminPasswordAndHandover(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := users.NewService(users.NewRepo(pool))

	var facID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO faculties (code, name) VALUES ('ECON', 'Economics') RETURNING id`).Scan(&facID); err != nil {
		t.Fatalf("insert faculty: %v", err)
	}

	// Защита: роль декана без факультета отвергается.
	if _, err := svc.Create(ctx, users.CreateInput{
		Username: "dean_nofac",
		FullName: "No Fac",
		Role:     platformauth.RoleDean,
		Password: "StrongPassword1!",
	}); !errors.Is(err, users.ErrValidation) {
		t.Fatalf("expected ErrValidation for dean without faculty, got %v", err)
	}

	admin1, err := svc.Create(ctx, users.CreateInput{
		Username: "admin1",
		FullName: "Admin One",
		Role:     platformauth.RoleAdmin,
		Password: "StrongPassword1!",
	})
	if err != nil {
		t.Fatalf("create admin: %v", err)
	}

	// Нельзя отключить единственного активного админа.
	inactive := false
	if _, err := svc.Update(ctx, admin1.ID, users.UpdateInput{IsActive: &inactive}); !errors.Is(err, users.ErrLastActiveAdmin) {
		t.Fatalf("expected ErrLastActiveAdmin, got %v", err)
	}

	// Короткий пароль (<10) отвергается; смена сбрасывает must_change_password.
	if err := svc.ChangePassword(ctx, admin1.ID, "short", false); !errors.Is(err, users.ErrValidation) {
		t.Fatalf("short password err = %v, want ErrValidation", err)
	}
	if err := svc.ChangePassword(ctx, admin1.ID, "NewStrongPassword2026!", false); err != nil {
		t.Fatalf("ChangePassword: %v", err)
	}
	afterPwd, err := svc.Get(ctx, admin1.ID)
	if err != nil || afterPwd.MustChangePassword {
		t.Fatalf("expected MustChangePassword=false, got %+v err=%v", afterPwd, err)
	}

	teacherOld, err := svc.Create(ctx, users.CreateInput{
		Username:  "t_old",
		FullName:  "Teacher Old",
		Role:      platformauth.RoleTeacher,
		FacultyID: &facID,
		Password:  "StrongPassword1!",
	})
	if err != nil {
		t.Fatalf("create teacher: %v", err)
	}

	var groupID uuid.UUID
	if err := pool.QueryRow(ctx, `
		INSERT INTO study_groups (faculty_id, name, admission_year, shift, curator_id)
		VALUES ($1, 'YK-101', 2026, 'morning', $2)
		RETURNING id
	`, facID, teacherOld.ID).Scan(&groupID); err != nil {
		t.Fatalf("insert group: %v", err)
	}

	res, err := svc.Handover(ctx, users.HandoverInput{
		FromUserID:         teacherOld.ID,
		NewUsername:        "t_new",
		NewFullName:        "Teacher New",
		NewPassword:        "NewStrongPass1!",
		MustChangePassword: true,
	})
	if err != nil {
		t.Fatalf("Handover: %v", err)
	}
	if res.DeactivatedUser.IsActive {
		t.Fatalf("old user must be deactivated")
	}
	if !res.NewUser.IsActive || res.NewUser.Role != platformauth.RoleTeacher || res.GroupsTransferred != 1 {
		t.Fatalf("unexpected handover result: %+v", res)
	}
	var newCurator uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT curator_id FROM study_groups WHERE id = $1`, groupID).Scan(&newCurator); err != nil {
		t.Fatalf("check curator: %v", err)
	}
	if newCurator != res.NewUser.ID {
		t.Fatalf("group curator = %v, want %v", newCurator, res.NewUser.ID)
	}

	// Фильтрация, поиск и курсорная пагинация пользователей.
	filtered, hasMore, err := svc.ListFiltered(ctx, users.ListFilter{
		FacultyID: &facID,
		Query:     "t_new",
		Limit:     1,
		Offset:    0,
	})
	if err != nil || len(filtered) != 1 || hasMore || filtered[0].Username != "t_new" {
		t.Fatalf("ListFiltered query t_new: got len=%d hasMore=%v err=%v", len(filtered), hasMore, err)
	}
	allUsers, err := svc.ListAll(ctx)
	if err != nil || len(allUsers) < 3 {
		t.Fatalf("ListAll: got len=%d err=%v", len(allUsers), err)
	}

	// Проверка длины пароля в рунах (5 кириллических/туркменских букв = 10 байт < 10 символов).
	if err := svc.ChangePassword(ctx, admin1.ID, "Абвгд", false); !errors.Is(err, users.ErrValidation) {
		t.Fatalf("5-rune 10-byte password err = %v, want ErrValidation", err)
	}
	// Проверка ChangeSelfPassword (неверный текущий -> ErrInvalidCurrentPassword, верный -> успех).
	if err := svc.ChangeSelfPassword(ctx, admin1.ID, "WrongCurr!", "ValidSelfPass2026!"); !errors.Is(err, users.ErrInvalidCurrentPassword) {
		t.Fatalf("wrong current password err = %v, want ErrInvalidCurrentPassword", err)
	}
	if err := svc.ChangeSelfPassword(ctx, admin1.ID, "NewStrongPassword2026!", "ValidSelfPass2026!"); err != nil {
		t.Fatalf("ChangeSelfPassword valid: %v", err)
	}
}
