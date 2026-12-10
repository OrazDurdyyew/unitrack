package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func (s *Server) GetInstitutionSettings(w http.ResponseWriter, r *http.Request) {
	inst, err := s.settings.GetInstitution(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения настроек университета", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapInstitutionSettings(inst))
}

func (s *Server) UpdateInstitutionSettings(w http.ResponseWriter, r *http.Request, _ gen.UpdateInstitutionSettingsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateInstitutionRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var defaultLocale, dormMode *string
	if body.DefaultLocale != nil {
		v := string(*body.DefaultLocale)
		defaultLocale = &v
	}
	if body.DormitoryCheckMode != nil {
		v := string(*body.DormitoryCheckMode)
		dormMode = &v
	}
	inst, err := s.settings.UpdateInstitution(r.Context(), settings.UpdateInstitutionInput{
		InstitutionName:       body.InstitutionName,
		InstitutionShortName:  body.InstitutionShortName,
		DefaultLocale:         defaultLocale,
		Timezone:              body.Timezone,
		MaxBackdateDays:       body.MaxBackdateDays,
		RiskAbsencesThreshold: body.RiskAbsencesThreshold,
		AllowAdhocReports:     body.AllowAdhocReports,
		DormitoryCheckMode:    dormMode,
		DefaultDurationYears:  body.DefaultDurationYears,
	})
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации настроек", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения настроек университета", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "institution_settings", nil, nil, inst)
	httpserver.WriteJSON(w, http.StatusOK, mapInstitutionSettings(inst))
}

func (s *Server) GetInstitutionLogo(w http.ResponseWriter, r *http.Request) {
	logo, err := s.settings.GetInstitutionLogo(r.Context())
	if errors.Is(err, settings.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Логотип университета не задан", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения логотипа университета", "")
		return
	}
	w.Header().Set("Content-Type", logo.ContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.Header().Set("Content-Length", strconv.Itoa(len(logo.Data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(logo.Data)
}

func (s *Server) UploadInstitutionLogo(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)

	r.Body = http.MaxBytesReader(w, r.Body, settings.MaxInstitutionLogoBytes+(64<<10))
	if err := r.ParseMultipartForm(settings.MaxInstitutionLogoBytes); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Размер изображения превышает 2 МБ", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректная форма загрузки логотипа", "")
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Файл логотипа не передан", "")
		return
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, settings.MaxInstitutionLogoBytes+1))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Ошибка чтения файла логотипа", "")
		return
	}
	if len(data) > settings.MaxInstitutionLogoBytes {
		httpserver.WriteProblem(w, r, http.StatusRequestEntityTooLarge, "payload_too_large", "Размер изображения превышает 2 МБ", "")
		return
	}

	inst, err := s.settings.SetInstitutionLogo(r.Context(), data)
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректный формат изображения", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения логотипа университета", "")
		return
	}
	s.recordAudit(r, actorID, "updated", "institution_logo", nil, map[string]any{"size_bytes": len(data)})
	httpserver.WriteJSON(w, http.StatusOK, mapInstitutionSettings(inst))
}

func (s *Server) DeleteInstitutionLogo(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	if err := s.settings.DeleteInstitutionLogo(r.Context()); err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления логотипа университета", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "institution_logo", nil, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ListCustomFields(w http.ResponseWriter, r *http.Request, params gen.ListCustomFieldsParams) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	entityType := ""
	if params.EntityType != nil {
		entityType = string(*params.EntityType)
	}
	includeInactive := params.IncludeInactive != nil && *params.IncludeInactive
	items, err := s.settings.ListCustomFields(r.Context(), entityType, includeInactive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения дополнительных полей", "")
		return
	}
	out := make([]gen.CustomField, 0, len(items))
	for _, f := range items {
		out = append(out, mapCustomField(f))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateCustomField(w http.ResponseWriter, r *http.Request, _ gen.CreateCustomFieldParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.CreateCustomFieldRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var opts []string
	if body.Options != nil {
		opts = *body.Options
	}
	f, err := s.settings.CreateCustomField(r.Context(), settings.CreateCustomFieldInput{
		EntityType: string(body.EntityType),
		Code:       derefString(body.Code),
		Label:      body.Label,
		FieldType:  string(body.FieldType),
		Options:    opts,
		IsRequired: body.IsRequired != nil && *body.IsRequired,
		SortOrder:  derefInt(body.SortOrder, 0),
	})
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации поля", err.Error())
		return
	}
	if errors.Is(err, settings.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Поле с таким кодом уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания дополнительного поля", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "custom_field", &f.ID, nil, f)
	httpserver.WriteJSON(w, http.StatusCreated, mapCustomField(f))
}

func (s *Server) UpdateCustomField(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateCustomFieldParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateCustomFieldRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var opts []string
	if body.Options != nil {
		opts = *body.Options
	}
	f, err := s.settings.UpdateCustomField(r.Context(), id, settings.UpdateCustomFieldInput{
		Label:      body.Label,
		Options:    opts,
		HasOptions: body.Options != nil,
		IsRequired: body.IsRequired,
		SortOrder:  body.SortOrder,
		IsActive:   body.IsActive,
	})
	if errors.Is(err, settings.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Дополнительное поле не найдено", "")
		return
	}
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации поля", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления поля", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "custom_field", &f.ID, nil, f)
	httpserver.WriteJSON(w, http.StatusOK, mapCustomField(f))
}

func (s *Server) DeleteCustomField(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	if err := s.settings.DeleteCustomField(r.Context(), id); errors.Is(err, settings.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Дополнительное поле не найдено", "")
		return
	} else if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления дополнительного поля", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "custom_field", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ListRolePermissions(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermAdminsManage); !ok {
		return
	}
	items, err := s.settings.ListRolePermissions(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения прав ролей", "")
		return
	}
	mapped := make([]gen.RolePermissionsItem, 0, len(items))
	for _, it := range items {
		mapped = append(mapped, gen.RolePermissionsItem{
			Role:        gen.UserRole(it.Role),
			Permissions: it.Permissions,
			IsCustom:    it.IsCustom,
		})
	}
	allPerms := make([]string, len(settings.AllPermissions))
	copy(allPerms, settings.AllPermissions)
	httpserver.WriteJSON(w, http.StatusOK, gen.RolePermissionsResponse{
		Items:          mapped,
		AllPermissions: allPerms,
	})
}

func (s *Server) UpdateRolePermissions(w http.ResponseWriter, r *http.Request, role gen.UserRole, _ gen.UpdateRolePermissionsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAdminsManage)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateRolePermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	updated, err := s.settings.UpdateRolePermissions(r.Context(), platformauth.Role(role), body.Permissions)
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации прав роли", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения прав роли", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "role_permissions", nil, nil, updated)
	httpserver.WriteJSON(w, http.StatusOK, gen.RolePermissionsItem{
		Role:        gen.UserRole(updated.Role),
		Permissions: updated.Permissions,
		IsCustom:    updated.IsCustom,
	})
}

func (s *Server) ListManageReportTypes(w http.ResponseWriter, r *http.Request, params gen.ListManageReportTypesParams) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	includeInactive := params.IncludeInactive != nil && *params.IncludeInactive
	items, err := s.reports.ListTypesFiltered(r.Context(), params.FacultyId, includeInactive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения типов проверок", "")
		return
	}
	out := make([]gen.ManageReportType, 0, len(items))
	for _, rt := range items {
		out = append(out, mapManageReportType(rt))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) UpdateReportType(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateReportTypeParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var body gen.UpdateReportTypeRequest
	if err := json.Unmarshal(rawBody, &body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var rawKeys map[string]json.RawMessage
	_ = json.Unmarshal(rawBody, &rawKeys)

	in := reports.UpdateReportTypeInput{
		Name:                body.Name,
		ByShift:             body.ByShift,
		DormitoryOnly:       body.DormitoryOnly,
		RequiresTitle:       body.RequiresTitle,
		ExpectedDaily:       body.ExpectedDaily,
		DueTime:             body.DueTime,
		SortOrder:           body.SortOrder,
		AllowMultiplePerDay: body.AllowMultiplePerDay,
		IsActive:            body.IsActive,
	}
	if _, hasFaculty := rawKeys["faculty_id"]; hasFaculty {
		fid := body.FacultyId
		in.FacultyID = &fid
	}
	if body.Weekdays != nil {
		weekdays, err := parseWeekdays(*body.Weekdays)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректный день недели", err.Error())
			return
		}
		in.Weekdays = weekdays
		in.HasWeekdays = true
	}

	rt, err := s.reports.UpdateType(r.Context(), id, in)
	if errors.Is(err, reports.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Тип проверки не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления типа проверки", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "report_type", &rt.ID, nil, map[string]any{"name": rt.Name, "is_active": rt.IsActive})
	httpserver.WriteJSON(w, http.StatusOK, mapManageReportType(rt))
}

func (s *Server) DeleteReportType(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	err := s.reports.DeleteType(r.Context(), id)
	if errors.Is(err, reports.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Тип проверки не найден", "")
		return
	}
	if errors.Is(err, reports.ErrReportTypeInUse) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "report_type_in_use", "Нельзя удалить тип проверки, по которому уже существуют отчёты", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления типа проверки", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "report_type", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) HandoverUser(w http.ResponseWriter, r *http.Request, fromID openapi_types.UUID, _ gen.HandoverUserParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	if claims.Subject == fromID.String() {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "cannot_deactivate_self", "Нельзя заменить собственную учётную запись", "")
		return
	}
	target, err := s.users.Get(r.Context(), fromID)
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователя", "")
		return
	}
	if !platformauth.CanManageRole(claims.Role, target.Role) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Заменять администраторов может только администратор", "")
		return
	}

	var body gen.HandoverUserRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	mustChange := true
	if body.MustChangePassword != nil {
		mustChange = *body.MustChangePassword
	}
	res, err := s.users.Handover(r.Context(), users.HandoverInput{
		FromUserID:         fromID,
		ToUserID:           body.ToUserId,
		NewUsername:        derefString(body.NewUsername),
		NewFullName:        derefString(body.NewFullName),
		NewPassword:        derefString(body.NewPassword),
		MustChangePassword: mustChange,
	})
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if errors.Is(err, users.ErrUsernameTaken) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "username_taken", "Логин нового сотрудника уже занят", "")
		return
	}
	if errors.Is(err, users.ErrLastActiveAdmin) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "last_active_admin", "Нельзя убрать последнего активного администратора", "")
		return
	}
	if errors.Is(err, users.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации передачи дел", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка передачи дел сотрудника", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "handover", "user", &fromID, nil, map[string]any{
		"to_user_id":         res.NewUser.ID,
		"groups_transferred": res.GroupsTransferred,
		"drafts_transferred": res.DraftsTransferred,
	})
	httpserver.WriteJSON(w, http.StatusOK, gen.HandoverUserResponse{
		DeactivatedUser:   mapUser(res.DeactivatedUser),
		NewUser:           mapUser(res.NewUser),
		GroupsTransferred: int(res.GroupsTransferred),
		DraftsTransferred: int(res.DraftsTransferred),
	})
}

func mapInstitutionSettings(inst settings.Institution) gen.InstitutionSettings {
	out := gen.InstitutionSettings{
		InstitutionName:       inst.InstitutionName,
		InstitutionShortName:  inst.InstitutionShortName,
		DefaultLocale:         gen.InstitutionDefaultLocale(inst.DefaultLocale),
		Timezone:              inst.Timezone,
		MaxBackdateDays:       inst.MaxBackdateDays,
		RiskAbsencesThreshold: inst.RiskAbsencesThreshold,
		AllowAdhocReports:     inst.AllowAdhocReports,
		DormitoryCheckMode:    gen.DormitoryCheckMode(inst.DormitoryCheckMode),
		DefaultDurationYears:  inst.DefaultDurationYears,
	}
	if inst.LogoUpdatedAt != nil {
		u := fmt.Sprintf("/api/v1/settings/institution/logo?v=%d", inst.LogoUpdatedAt.UnixMilli())
		out.LogoUrl = &u
	}
	if !inst.UpdatedAt.IsZero() {
		ts := inst.UpdatedAt
		out.UpdatedAt = &ts
	}
	return out
}

func mapCustomField(f settings.CustomField) gen.CustomField {
	opts := f.Options
	if opts == nil {
		opts = []string{}
	}
	return gen.CustomField{
		Id:         f.ID,
		EntityType: gen.CustomFieldEntityType(f.EntityType),
		Code:       f.Code,
		Label:      f.Label,
		FieldType:  gen.CustomFieldType(f.FieldType),
		Options:    opts,
		IsRequired: f.IsRequired,
		SortOrder:  f.SortOrder,
		IsActive:   f.IsActive,
	}
}

func mapManageReportType(rt reports.ReportType) gen.ManageReportType {
	weekdays := make([]int, 0, len(rt.Weekdays))
	for _, wd := range rt.Weekdays {
		weekdays = append(weekdays, int(wd))
	}
	return gen.ManageReportType{
		Id:                  rt.ID,
		Code:                rt.Code,
		Name:                rt.Name,
		FacultyId:           rt.FacultyID,
		ByShift:             rt.ByShift,
		DormitoryOnly:       rt.DormitoryOnly,
		RequiresTitle:       rt.RequiresTitle,
		ExpectedDaily:       rt.ExpectedDaily,
		DueTime:             rt.DueTime,
		Weekdays:            weekdays,
		SortOrder:           rt.SortOrder,
		AllowMultiplePerDay: rt.AllowMultiplePerDay,
		IsActive:            rt.IsActive,
	}
}

func derefInt(v *int, fallback int) int {
	if v == nil {
		return fallback
	}
	return *v
}

func derefString(v *string) string {
	if v == nil {
		return ""
	}
	return *v
}

func (s *Server) ListStudentRemovalReasons(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.settings.ListStudentRemovalReasons(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения причин удаления студентов", "")
		return
	}
	out := make([]gen.StudentRemovalReason, 0, len(items))
	for _, it := range items {
		out = append(out, mapStudentRemovalReason(it))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateStudentRemovalReason(w http.ResponseWriter, r *http.Request, _ gen.CreateStudentRemovalReasonParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.CreateStudentRemovalReasonRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	created, err := s.settings.CreateStudentRemovalReason(r.Context(), settings.CreateStudentRemovalReasonInput{
		Code:            derefString(body.Code),
		Name:            body.Name,
		RequiresComment: body.RequiresComment != nil && *body.RequiresComment,
		SortOrder:       derefInt(body.SortOrder, 100),
	})
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации причины удаления", err.Error())
		return
	}
	if errors.Is(err, settings.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Причина с таким кодом уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания причины удаления студента", "")
		return
	}
	s.recordAudit(r, actorID, "created", "student_removal_reason", &created.ID, created)
	httpserver.WriteJSON(w, http.StatusCreated, mapStudentRemovalReason(created))
}

func (s *Server) UpdateStudentRemovalReason(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateStudentRemovalReasonParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.UpdateStudentRemovalReasonRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	updated, err := s.settings.UpdateStudentRemovalReason(r.Context(), id, settings.UpdateStudentRemovalReasonInput{
		Name:            body.Name,
		RequiresComment: body.RequiresComment,
		SortOrder:       body.SortOrder,
	})
	if errors.Is(err, settings.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Причина удаления не найдена", "")
		return
	}
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации причины удаления", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления причины удаления студента", "")
		return
	}
	s.recordAudit(r, actorID, "updated", "student_removal_reason", &updated.ID, updated)
	httpserver.WriteJSON(w, http.StatusOK, mapStudentRemovalReason(updated))
}

func (s *Server) DeleteStudentRemovalReason(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	if err := s.settings.DeleteStudentRemovalReason(r.Context(), id); errors.Is(err, settings.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Причина удаления не найдена", "")
		return
	} else if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления причины удаления студента", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "student_removal_reason", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func mapStudentRemovalReason(r settings.StudentRemovalReason) gen.StudentRemovalReason {
	return gen.StudentRemovalReason{
		Id:              r.ID,
		Code:            r.Code,
		Name:            r.Name,
		RequiresComment: r.RequiresComment,
		SortOrder:       r.SortOrder,
	}
}

func parseWeekdays(raw []int) ([]int16, error) {
	out := make([]int16, 0, len(raw))
	for _, wd := range raw {
		switch wd {
		case 1:
			out = append(out, 1)
		case 2:
			out = append(out, 2)
		case 3:
			out = append(out, 3)
		case 4:
			out = append(out, 4)
		case 5:
			out = append(out, 5)
		case 6:
			out = append(out, 6)
		case 7:
			out = append(out, 7)
		default:
			return nil, fmt.Errorf("день недели должен быть от 1 до 7, получено %d", wd)
		}
	}
	return out, nil
}
