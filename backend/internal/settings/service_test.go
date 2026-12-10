package settings_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/testdb"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
)

func TestSettings_InstitutionCustomFieldsAndRolePermissions(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := settings.NewService(pool)
	t.Cleanup(platformauth.ClearRolePermissionsOverrides)

	// 1. Institution settings read + valid/invalid updates.
	inst, err := svc.GetInstitution(ctx)
	if err != nil || inst.InstitutionName == "" || inst.Timezone == "" {
		t.Fatalf("GetInstitution: got %+v err=%v", inst, err)
	}

	updated, err := svc.UpdateInstitution(ctx, settings.UpdateInstitutionInput{
		InstitutionName:       new("Туркменский государственный институт экономики и управления"),
		InstitutionShortName:  new("ТГИЭУ"),
		DefaultLocale:         new("ru"),
		Timezone:              new("Asia/Ashgabat"),
		MaxBackdateDays:       new(14),
		RiskAbsencesThreshold: new(4),
		AllowAdhocReports:     new(false),
		DormitoryCheckMode:    new("by_room"),
		DefaultDurationYears:  new(4),
	})
	if err != nil {
		t.Fatalf("UpdateInstitution valid: %v", err)
	}
	if updated.InstitutionShortName != "ТГИЭУ" || updated.DormitoryCheckMode != "by_room" || updated.AllowAdhocReports || updated.DefaultDurationYears != 4 {
		t.Fatalf("unexpected updated institution: %+v", updated)
	}

	for _, bad := range []settings.UpdateInstitutionInput{
		{DefaultLocale: new("en")},
		{Timezone: new("Invalid/Zone")},
		{MaxBackdateDays: new(400)},
		{RiskAbsencesThreshold: new(0)},
		{DormitoryCheckMode: new("invalid_mode")},
		{DefaultDurationYears: new(0)},
		{DefaultDurationYears: new(9)},
	} {
		if _, err := svc.UpdateInstitution(ctx, bad); !errors.Is(err, settings.ErrValidation) {
			t.Fatalf("expected ErrValidation for %+v, got %v", bad, err)
		}
	}

	// 2. Custom fields CRUD + validation.
	cfNum, err := svc.CreateCustomField(ctx, settings.CreateCustomFieldInput{
		EntityType: "student",
		Code:       "gpa_score",
		Label:      "Средний балл",
		FieldType:  "number",
		IsRequired: true,
		SortOrder:  10,
	})
	if err != nil {
		t.Fatalf("CreateCustomField number: %v", err)
	}
	cfSel, err := svc.CreateCustomField(ctx, settings.CreateCustomFieldInput{
		EntityType: "student",
		Code:       "scholarship",
		Label:      "Стипендия",
		FieldType:  "select",
		Options:    []string{"Повышенная", "Обычная"},
		SortOrder:  20,
	})
	if err != nil {
		t.Fatalf("CreateCustomField select: %v", err)
	}
	if _, err := svc.CreateCustomField(ctx, settings.CreateCustomFieldInput{
		EntityType: "student",
		Code:       "gpa_score",
		Label:      "Дубликат",
		FieldType:  "text",
	}); !errors.Is(err, settings.ErrConflict) {
		t.Fatalf("expected ErrConflict on duplicate custom field, got %v", err)
	}

	activeStudentFields, err := svc.ListCustomFields(ctx, "student", false)
	if err != nil || len(activeStudentFields) != 2 {
		t.Fatalf("ListCustomFields student: len=%d err=%v", len(activeStudentFields), err)
	}

	if err := svc.ValidateCustomFieldValues(ctx, "student", map[string]any{}, true); !errors.Is(err, settings.ErrValidation) {
		t.Fatalf("expected ErrValidation when required field omitted, got %v", err)
	}
	if err := svc.ValidateCustomFieldValues(ctx, "student", map[string]any{"gpa_score": "not-num"}, true); !errors.Is(err, settings.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid number, got %v", err)
	}
	if err := svc.ValidateCustomFieldValues(ctx, "student", map[string]any{"gpa_score": "4.8", "scholarship": "Неверно"}, true); !errors.Is(err, settings.ErrValidation) {
		t.Fatalf("expected ErrValidation for invalid select option, got %v", err)
	}
	if err := svc.ValidateCustomFieldValues(ctx, "student", map[string]any{"gpa_score": 4.8, "scholarship": "Повышенная"}, true); err != nil {
		t.Fatalf("expected valid custom field values, got %v", err)
	}

	deactivated, err := svc.UpdateCustomField(ctx, cfSel.ID, settings.UpdateCustomFieldInput{IsActive: new(false)})
	if err != nil || deactivated.IsActive {
		t.Fatalf("UpdateCustomField deactivate: got %+v err=%v", deactivated, err)
	}
	onlyActive, err := svc.ListCustomFields(ctx, "student", false)
	if err != nil || len(onlyActive) != 1 || onlyActive[0].ID != cfNum.ID {
		t.Fatalf("ListCustomFields active only: got %+v err=%v", onlyActive, err)
	}

	// 3. Role permissions overrides + admin lock + sync.
	if _, err := svc.UpdateRolePermissions(ctx, platformauth.RoleTeacher, []string{"unknown:perm"}); !errors.Is(err, settings.ErrValidation) {
		t.Fatalf("expected ErrValidation for unknown permission, got %v", err)
	}
	adminItem, err := svc.UpdateRolePermissions(ctx, platformauth.RoleAdmin, []string{})
	if err != nil {
		t.Fatalf("UpdateRolePermissions admin: %v", err)
	}
	if !slices.Contains(adminItem.Permissions, platformauth.PermAdminsManage) || !slices.Contains(adminItem.Permissions, platformauth.PermUsersWrite) {
		t.Fatalf("admin must retain critical permissions, got %+v", adminItem.Permissions)
	}

	teacherItem, err := svc.UpdateRolePermissions(ctx, platformauth.RoleTeacher, []string{platformauth.PermReportsRead, platformauth.PermAnalyticsRead})
	if err != nil || !teacherItem.IsCustom || len(teacherItem.Permissions) != 2 {
		t.Fatalf("UpdateRolePermissions teacher: got %+v err=%v", teacherItem, err)
	}

	platformauth.ClearRolePermissionsOverrides()
	if err := svc.SyncRolePermissions(ctx); err != nil {
		t.Fatalf("SyncRolePermissions: %v", err)
	}
	if !platformauth.HasPermission(platformauth.RoleTeacher, platformauth.PermAnalyticsRead) {
		t.Fatalf("expected synced teacher permission %s", platformauth.PermAnalyticsRead)
	}
}

func TestSettings_StudentRemovalReasonsCRUD(t *testing.T) {
	pool := testdb.New(t)
	ctx := context.Background()
	svc := settings.NewService(pool)

	initial, err := svc.ListStudentRemovalReasons(ctx)
	if err != nil || len(initial) < 5 {
		t.Fatalf("expected seeded removal reasons >= 5, got len=%d err=%v", len(initial), err)
	}

	created, err := svc.CreateStudentRemovalReason(ctx, settings.CreateStudentRemovalReasonInput{
		Name:            "Ошибочный дубликат из импорта",
		RequiresComment: true,
		SortOrder:       5,
	})
	if err != nil {
		t.Fatalf("CreateStudentRemovalReason: %v", err)
	}
	if created.Code == "" || !created.RequiresComment || created.SortOrder != 5 {
		t.Fatalf("unexpected created reason: %+v", created)
	}

	if _, err := svc.CreateStudentRemovalReason(ctx, settings.CreateStudentRemovalReasonInput{
		Name: "А",
	}); !errors.Is(err, settings.ErrValidation) {
		t.Fatalf("expected ErrValidation for short name, got %v", err)
	}

	newName := "Техническая ошибка приёма"
	newReq := false
	updated, err := svc.UpdateStudentRemovalReason(ctx, created.ID, settings.UpdateStudentRemovalReasonInput{
		Name:            &newName,
		RequiresComment: &newReq,
	})
	if err != nil {
		t.Fatalf("UpdateStudentRemovalReason: %v", err)
	}
	if updated.Name != newName || updated.RequiresComment {
		t.Fatalf("unexpected updated reason: %+v", updated)
	}

	if err := svc.DeleteStudentRemovalReason(ctx, created.ID); err != nil {
		t.Fatalf("DeleteStudentRemovalReason: %v", err)
	}
	if err := svc.DeleteStudentRemovalReason(ctx, created.ID); !errors.Is(err, settings.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after permanent delete, got %v", err)
	}

	autoField, err := svc.CreateCustomField(ctx, settings.CreateCustomFieldInput{
		EntityType: "study_group",
		Label:      "Hemishe nyzam",
		FieldType:  "boolean",
	})
	if err != nil || autoField.Code == "" {
		t.Fatalf("CreateCustomField auto code: got %+v err=%v", autoField, err)
	}
	if err := svc.DeleteCustomField(ctx, autoField.ID); err != nil {
		t.Fatalf("DeleteCustomField: %v", err)
	}
	if err := svc.DeleteCustomField(ctx, autoField.ID); !errors.Is(err, settings.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after DeleteCustomField, got %v", err)
	}
}
