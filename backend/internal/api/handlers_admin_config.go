package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

func (s *Server) registerAdminConfigRoutes(r chi.Router) {
	// Профиль университета: GET доступен всем (чтобы показать название и язык вуза на экране входа).
	r.Get(httpserver.BasePath+"/settings/institution", s.GetInstitutionSettings)
	r.Patch(httpserver.BasePath+"/settings/institution", s.UpdateInstitutionSettings)

	// Дополнительные поля карточек студентов и групп.
	r.Get(httpserver.BasePath+"/settings/custom-fields", s.ListCustomFields)
	r.Post(httpserver.BasePath+"/settings/custom-fields", s.CreateCustomField)
	r.Patch(httpserver.BasePath+"/settings/custom-fields/{id}", s.UpdateCustomField)

	// Матрица прав ролей.
	r.Get(httpserver.BasePath+"/settings/role-permissions", s.ListRolePermissions)
	r.Put(httpserver.BasePath+"/settings/role-permissions/{role}", s.UpdateRolePermissions)

	// Расширенное управление типами проверок (включая правила по факультетам и деактивацию).
	r.Get(httpserver.BasePath+"/report-types/manage", s.ListManageReportTypes)
	r.Patch(httpserver.BasePath+"/report-types/{id}", s.UpdateReportType)

	// Передача дел при замене сотрудника.
	r.Post(httpserver.BasePath+"/users/{id}/handover", s.HandoverUser)
}

func (s *Server) GetInstitutionSettings(w http.ResponseWriter, r *http.Request) {
	inst, err := s.settings.GetInstitution(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения настроек университета", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, inst)
}

func (s *Server) UpdateInstitutionSettings(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body settings.UpdateInstitutionInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	inst, err := s.settings.UpdateInstitution(r.Context(), body)
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации настроек", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения настроек университета", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "institution_settings", nil, nil, inst)
	httpserver.WriteJSON(w, http.StatusOK, inst)
}

func (s *Server) ListCustomFields(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	entityType := r.URL.Query().Get("entity_type")
	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	items, err := s.settings.ListCustomFields(r.Context(), entityType, includeInactive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения дополнительных полей", "")
		return
	}
	if items == nil {
		items = []settings.CustomField{}
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) CreateCustomField(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body settings.CreateCustomFieldInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	f, err := s.settings.CreateCustomField(r.Context(), body)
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
	httpserver.WriteJSON(w, http.StatusCreated, f)
}

func (s *Server) UpdateCustomField(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный идентификатор поля", "")
		return
	}
	var raw struct {
		Label      *string  `json:"label"`
		Options    []string `json:"options"`
		IsRequired *bool    `json:"is_required"`
		SortOrder  *int     `json:"sort_order"`
		IsActive   *bool    `json:"is_active"`
	}
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	f, err := s.settings.UpdateCustomField(r.Context(), id, settings.UpdateCustomFieldInput{
		Label:      raw.Label,
		Options:    raw.Options,
		HasOptions: raw.Options != nil,
		IsRequired: raw.IsRequired,
		SortOrder:  raw.SortOrder,
		IsActive:   raw.IsActive,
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
	httpserver.WriteJSON(w, http.StatusOK, f)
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
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{
		"items":           items,
		"all_permissions": settings.AllPermissions,
	})
}

func (s *Server) UpdateRolePermissions(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAdminsManage)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	role := platformauth.Role(chi.URLParam(r, "role"))
	var body struct {
		Permissions []string `json:"permissions"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	updated, err := s.settings.UpdateRolePermissions(r.Context(), role, body.Permissions)
	if errors.Is(err, settings.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации прав роли", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения прав роли", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "role_permissions", nil, nil, updated)
	httpserver.WriteJSON(w, http.StatusOK, updated)
}

func (s *Server) ListManageReportTypes(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	var facultyID *uuid.UUID
	if raw := r.URL.Query().Get("faculty_id"); raw != "" {
		parsed, err := uuid.Parse(raw)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный faculty_id", "")
			return
		}
		facultyID = &parsed
	}
	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	items, err := s.reports.ListTypesFiltered(r.Context(), facultyID, includeInactive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения типов проверок", "")
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, rt := range items {
		out = append(out, mapReportTypeExtended(rt))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) UpdateReportType(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный идентификатор типа отчёта", "")
		return
	}
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&raw); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var in reports.UpdateReportTypeInput
	if v, ok := raw["name"]; ok {
		var sVal string
		if err := json.Unmarshal(v, &sVal); err == nil {
			in.Name = &sVal
		}
	}
	if v, ok := raw["faculty_id"]; ok {
		var fVal *uuid.UUID
		if err := json.Unmarshal(v, &fVal); err == nil {
			in.FacultyID = &fVal
		}
	}
	if v, ok := raw["by_shift"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.ByShift = &bVal
		}
	}
	if v, ok := raw["dormitory_only"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.DormitoryOnly = &bVal
		}
	}
	if v, ok := raw["requires_title"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.RequiresTitle = &bVal
		}
	}
	if v, ok := raw["expected_daily"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.ExpectedDaily = &bVal
		}
	}
	if v, ok := raw["due_time"]; ok {
		var sVal *string
		if err := json.Unmarshal(v, &sVal); err == nil {
			in.DueTime = sVal
		}
	}
	if v, ok := raw["weekdays"]; ok {
		var wVal []int16
		if err := json.Unmarshal(v, &wVal); err == nil {
			in.Weekdays = wVal
			in.HasWeekdays = true
		}
	}
	if v, ok := raw["sort_order"]; ok {
		var iVal int
		if err := json.Unmarshal(v, &iVal); err == nil {
			in.SortOrder = &iVal
		}
	}
	if v, ok := raw["allow_multiple_per_day"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.AllowMultiplePerDay = &bVal
		}
	}
	if v, ok := raw["is_active"]; ok {
		var bVal bool
		if err := json.Unmarshal(v, &bVal); err == nil {
			in.IsActive = &bVal
		}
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
	httpserver.WriteJSON(w, http.StatusOK, mapReportTypeExtended(rt))
}

func (s *Server) HandoverUser(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	fromID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный идентификатор пользователя", "")
		return
	}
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

	var body struct {
		ToUserID           *uuid.UUID `json:"to_user_id"`
		NewUsername        string     `json:"new_username"`
		NewFullName        string     `json:"new_full_name"`
		NewPassword        string     `json:"new_password"`
		MustChangePassword *bool      `json:"must_change_password"`
	}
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
		ToUserID:           body.ToUserID,
		NewUsername:        body.NewUsername,
		NewFullName:        body.NewFullName,
		NewPassword:        body.NewPassword,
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
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{
		"deactivated_user":   mapUser(res.DeactivatedUser),
		"new_user":           mapUser(res.NewUser),
		"groups_transferred": res.GroupsTransferred,
		"drafts_transferred": res.DraftsTransferred,
	})
}

func mapReportTypeExtended(rt reports.ReportType) map[string]any {
	return map[string]any{
		"id":                     rt.ID,
		"code":                   rt.Code,
		"name":                   rt.Name,
		"faculty_id":             rt.FacultyID,
		"by_shift":               rt.ByShift,
		"dormitory_only":         rt.DormitoryOnly,
		"requires_title":         rt.RequiresTitle,
		"expected_daily":         rt.ExpectedDaily,
		"due_time":               rt.DueTime,
		"weekdays":               rt.Weekdays,
		"sort_order":             rt.SortOrder,
		"allow_multiple_per_day": rt.AllowMultiplePerDay,
		"is_active":              rt.IsActive,
	}
}
