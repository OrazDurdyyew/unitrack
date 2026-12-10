package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/calendar"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func (s *Server) validateCurator(ctx context.Context, curatorID uuid.UUID) (code, title string, ok bool) {
	u, err := s.users.Get(ctx, curatorID)
	if err != nil {
		return "invalid_curator", "Указанный куратор не найден", false
	}
	if !u.IsActive {
		return "invalid_curator", "Указанный куратор деактивирован", false
	}
	if u.Role != platformauth.RoleTeacher {
		return "invalid_curator", "Куратором можно назначить только преподавателя", false
	}
	return "", "", true
}

func (s *Server) CreateStudyGroup(w http.ResponseWriter, r *http.Request, _ gen.CreateStudyGroupParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.CreateStudyGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if !canAccessFaculty(claims, body.FacultyId) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанному факультету", "")
		return
	}
	if body.CuratorId != nil {
		if !platformauth.HasPermission(claims.Role, platformauth.PermCuratorsAssign) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав для назначения куратора", "")
			return
		}
		if code, title, valid := s.validateCurator(r.Context(), *body.CuratorId); !valid {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, code, title, "")
			return
		}
	}
	var customFields map[string]any
	if body.CustomFields != nil {
		customFields = *body.CustomFields
	}
	if s.settings != nil {
		if vErr := s.settings.ValidateCustomFieldValues(r.Context(), "study_group", customFields, true); errors.Is(vErr, settings.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации дополнительных полей", vErr.Error())
			return
		} else if vErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки дополнительных полей", "")
			return
		}
	}
	g, err := s.structure.CreateStudyGroupWithOptions(r.Context(), structure.CreateStudyGroupOptions{
		FacultyID:     body.FacultyId,
		Name:          body.Name,
		AdmissionYear: body.AdmissionYear,
		DurationYears: body.DurationYears,
		Shift:         string(body.Shift),
		CuratorID:     body.CuratorId,
		CustomFields:  customFields,
	})
	if errors.Is(err, structure.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректный год поступления или срок обучения", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Группа с таким названием уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания группы", "")
		return
	}
	s.recordAudit(r, actorID, "created", "study_group", &g.ID, map[string]string{"name": g.Name})
	httpserver.WriteJSON(w, http.StatusCreated, mapStudyGroup(g))
}

func (s *Server) UpdateStudyGroup(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateStudyGroupParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	existing, err := s.structure.GetStudyGroup(r.Context(), id)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения группы", "")
		return
	}
	if !canAccessFaculty(claims, existing.FacultyID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к группе другого факультета", "")
		return
	}

	actorID := claimsUserID(claims)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var body gen.UpdateStudyGroupRequest
	if err := json.Unmarshal(rawBody, &body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var rawKeys map[string]json.RawMessage
	_ = json.Unmarshal(rawBody, &rawKeys)
	_, hasCuratorKey := rawKeys["curator_id"]
	clearCurator := false
	if hasCuratorKey {
		if !platformauth.HasPermission(claims.Role, platformauth.PermCuratorsAssign) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав для назначения куратора", "")
			return
		}
		if body.CuratorId != nil {
			if code, title, valid := s.validateCurator(r.Context(), *body.CuratorId); !valid {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, code, title, "")
				return
			}
		} else {
			clearCurator = true
		}
	}

	var shiftStr, statusStr *string
	if body.Shift != nil {
		v := string(*body.Shift)
		shiftStr = &v
	}
	if body.Status != nil {
		v := string(*body.Status)
		statusStr = &v
	}
	_, hasCustomFields := rawKeys["custom_fields"]
	var customFields map[string]any
	if body.CustomFields != nil {
		customFields = *body.CustomFields
	}
	if hasCustomFields && s.settings != nil {
		if vErr := s.settings.ValidateCustomFieldValues(r.Context(), "study_group", customFields, false); errors.Is(vErr, settings.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации дополнительных полей", vErr.Error())
			return
		} else if vErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки дополнительных полей", "")
			return
		}
	}
	_, hasDurKey := rawKeys["duration_years"]
	clearDur := hasDurKey && body.DurationYears == nil
	g, err := s.structure.UpdateStudyGroupWithOptions(r.Context(), id, structure.UpdateStudyGroupOptions{
		Name:               body.Name,
		AdmissionYear:      body.AdmissionYear,
		DurationYears:      body.DurationYears,
		ClearDurationYears: clearDur,
		Shift:              shiftStr,
		Status:             statusStr,
		CuratorID:          body.CuratorId,
		ClearCurator:       clearCurator,
		CustomFields:       customFields,
		HasCustomFields:    hasCustomFields,
	})
	if errors.Is(err, structure.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректный год поступления или срок обучения", "")
		return
	}
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Конфликт названия группы", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления группы", "")
		return
	}
	s.recordAudit(r, actorID, "updated", "study_group", &g.ID, map[string]string{"name": g.Name, "status": g.Status})
	httpserver.WriteJSON(w, http.StatusOK, mapStudyGroup(g))
}

func (s *Server) UpdateStudent(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateStudentParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	current, err := s.students.Get(r.Context(), id)
	if errors.Is(err, students.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Студент не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения студента", "")
		return
	}
	allowedMap, _, err := s.allowedGroupIDs(r.Context(), claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
		return
	}
	if allowedMap != nil {
		if _, ok := allowedMap[current.GroupID]; !ok {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студенту другого факультета", "")
			return
		}
	}

	actorID := claimsUserID(claims)
	rawBytes, err := io.ReadAll(r.Body)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Ошибка чтения тела запроса", "")
		return
	}
	var body gen.UpdateStudentRequest
	if err := json.Unmarshal(rawBytes, &body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(rawBytes, &rawMap); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	_, hasDorm := rawMap["dormitory_id"]
	clearDorm := hasDorm && body.DormitoryId == nil

	if body.GroupId != nil && allowedMap != nil {
		if _, ok := allowedMap[*body.GroupId]; !ok {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нельзя перевести студента в группу другого факультета", "")
			return
		}
	}
	var statusStr *string
	if body.Status != nil {
		v := string(*body.Status)
		statusStr = &v
	}
	_, hasCustomFields := rawMap["custom_fields"]
	var customFields map[string]any
	if body.CustomFields != nil {
		customFields = *body.CustomFields
	}
	if hasCustomFields && s.settings != nil {
		if vErr := s.settings.ValidateCustomFieldValues(r.Context(), "student", customFields, false); errors.Is(vErr, settings.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации дополнительных полей", vErr.Error())
			return
		} else if vErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки дополнительных полей", "")
			return
		}
	}
	st, err := s.students.Update(r.Context(), id, students.UpdateInput{
		FullName:          body.FullName,
		StudentCardNumber: body.StudentCardNumber,
		GroupID:           body.GroupId,
		IsGroupLeader:     body.IsGroupLeader,
		DormitoryID:       body.DormitoryId,
		ClearDormitory:    clearDorm,
		DormitoryRoom:     body.DormitoryRoom,
		Phone:             body.Phone,
		Status:            statusStr,
		CustomFields:      customFields,
		HasCustomFields:   hasCustomFields,
	})
	if errors.Is(err, students.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Студент не найден", "")
		return
	}
	if errors.Is(err, students.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Номер студенческого уже занят", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления студента", "")
		return
	}
	s.recordAudit(r, actorID, "updated", "student", &st.ID, map[string]string{"full_name": st.FullName, "status": st.Status})
	httpserver.WriteJSON(w, http.StatusOK, mapStudentScoped(st, allowedMap))
}

func (s *Server) UpdateAbsenceReason(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateAbsenceReasonParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReasonsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateAbsenceReasonRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	updated, err := s.reasons.Update(r.Context(), id, body.Name, body.RequiresDocument, body.RequiresComment, body.CountsAsAbsence, body.IsActive, body.SortOrder)
	if errors.Is(err, reasons.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Причина не найдена", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления причины", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "absence_reason", &updated.ID, nil, map[string]any{"is_active": updated.IsActive})
	httpserver.WriteJSON(w, http.StatusOK, gen.AbsenceReason{
		Id:               updated.ID,
		Code:             updated.Code,
		Name:             updated.Name,
		RequiresDocument: updated.RequiresDocument,
		RequiresComment:  updated.RequiresComment,
		CountsAsAbsence:  updated.CountsAsAbsence,
		IsActive:         updated.IsActive,
		SortOrder:        updated.SortOrder,
	})
}

func (s *Server) DeleteAbsenceReason(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReasonsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	if err := s.reasons.Delete(r.Context(), id); errors.Is(err, reasons.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Причина не найдена", "")
		return
	} else if errors.Is(err, reasons.ErrInUse) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Нельзя удалить причину, используемую в отчётах", "")
		return
	} else if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления причины", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "absence_reason", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ListRiskStudents(w http.ResponseWriter, r *http.Request, params gen.ListRiskStudentsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	var facultyID *uuid.UUID
	var groupIDs []uuid.UUID
	switch platformauth.ScopeForRole(claims.Role) {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": []gen.RiskStudentItem{}})
			return
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		_, ids, err := s.allowedGroupIDs(r.Context(), claims)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
			return
		}
		if len(ids) == 0 {
			httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": []gen.RiskStudentItem{}})
			return
		}
		groupIDs = ids
	case platformauth.ScopeAll:
	}

	minAbs := 5
	if params.MinAbsences != nil && *params.MinAbsences > 0 {
		minAbs = *params.MinAbsences
	} else if inst, sErr := s.settings.GetInstitution(r.Context()); sErr == nil && inst.RiskAbsencesThreshold > 0 {
		minAbs = inst.RiskAbsencesThreshold
	}
	rows, err := s.analytics.RiskStudents(r.Context(), params.DateFrom.Time, params.DateTo.Time, minAbs, facultyID, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка расчёта студентов риска", "")
		return
	}
	items := make([]gen.RiskStudentItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, gen.RiskStudentItem{
			StudentId:            row.StudentID,
			FullName:             row.FullName,
			GroupName:            row.GroupName,
			AbsencesTotal:        row.AbsencesTotal,
			AbsencesUndocumented: row.AbsencesUndocumented,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) ListDormitories(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.structure.ListDormitories(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения общежитий", "")
		return
	}
	out := make([]gen.Dormitory, 0, len(items))
	for _, d := range items {
		out = append(out, gen.Dormitory{Id: d.ID, Name: d.Name, IsActive: d.IsActive})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateDormitory(w http.ResponseWriter, r *http.Request, _ gen.CreateDormitoryParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.CreateDormitoryRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	d, err := s.structure.CreateDormitory(r.Context(), body.Name)
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Общежитие уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания общежития", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "dormitory", &d.ID, nil, map[string]string{"name": d.Name})
	httpserver.WriteJSON(w, http.StatusCreated, gen.Dormitory{Id: d.ID, Name: d.Name, IsActive: d.IsActive})
}

func (s *Server) ListAcademicYears(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.structure.ListAcademicYears(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения учебных лет", "")
		return
	}
	out := make([]gen.AcademicYear, 0, len(items))
	for _, y := range items {
		out = append(out, gen.AcademicYear{
			Id:        y.ID,
			Name:      y.Name,
			StartYear: y.StartYear,
			StartsAt:  toOpenAPIDate(y.StartsAt),
			EndsAt:    toOpenAPIDate(y.EndsAt),
			IsCurrent: y.IsCurrent,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateAcademicYear(w http.ResponseWriter, r *http.Request, _ gen.CreateAcademicYearParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.CreateAcademicYearRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	name := strings.TrimSpace(body.Name)
	if len(name) < 4 {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Название учебного года должно быть не короче 4 символов", "")
		return
	}
	startsAt := body.StartsAt.Time
	endsAt := body.EndsAt.Time
	if startsAt.IsZero() {
		startsAt = time.Now().UTC()
	}
	if endsAt.IsZero() {
		endsAt = startsAt.AddDate(1, 0, 0)
	}
	isCur := body.IsCurrent != nil && *body.IsCurrent
	y, err := s.structure.CreateAcademicYear(r.Context(), name, body.StartYear, startsAt, endsAt, isCur)
	if errors.Is(err, structure.ErrInvalidDates) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_dates", "Дата окончания должна быть позже даты начала", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Учебный год уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания учебного года", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "academic_year", &y.ID, nil, map[string]string{"name": y.Name})
	httpserver.WriteJSON(w, http.StatusCreated, gen.AcademicYear{
		Id:        y.ID,
		Name:      y.Name,
		StartYear: y.StartYear,
		StartsAt:  toOpenAPIDate(y.StartsAt),
		EndsAt:    toOpenAPIDate(y.EndsAt),
		IsCurrent: y.IsCurrent,
	})
}

func mapStudyGroup(g structure.StudyGroup) gen.StudyGroup {
	var customFields *map[string]any
	if len(g.CustomFields) > 0 {
		cf := g.CustomFields
		customFields = &cf
	}
	return gen.StudyGroup{
		Id:                     g.ID,
		FacultyId:              g.FacultyID,
		Name:                   g.Name,
		AdmissionYear:          g.AdmissionYear,
		Course:                 g.Course,
		DurationYears:          g.DurationYears,
		EffectiveDurationYears: g.EffectiveDurationYears,
		Shift:                  gen.StudyShift(g.Shift),
		CuratorId:              g.CuratorID,
		Status:                 gen.StudyGroupStatus(g.Status),
		CustomFields:           customFields,
	}
}

func (s *Server) UpdateFaculty(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateFacultyParams) {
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
	var body gen.UpdateFacultyRequest
	if err := json.Unmarshal(rawBody, &body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var rawKeys map[string]json.RawMessage
	_ = json.Unmarshal(rawBody, &rawKeys)
	_, hasModeKey := rawKeys["dormitory_check_mode"]
	clearMode := hasModeKey && body.DormitoryCheckMode == nil
	_, hasDurKey := rawKeys["default_duration_years"]
	clearDur := hasDurKey && body.DefaultDurationYears == nil

	f, err := s.structure.UpdateFacultyWithOptions(r.Context(), id, body.Code, body.Name, body.IsActive, body.DormitoryCheckMode, clearMode, body.DefaultDurationYears, clearDur)
	if errors.Is(err, structure.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректные параметры факультета", "")
		return
	}
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Факультет не найден", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Код факультета уже занят", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления факультета", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "faculty", &f.ID, nil, map[string]any{"name": f.Name, "is_active": f.IsActive})
	httpserver.WriteJSON(w, http.StatusOK, mapFaculty(f))
}

func (s *Server) UpdateDormitory(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateDormitoryParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateDormitoryRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var namePtr *string
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		if len(trimmed) < 2 {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Название общежития должно быть не короче 2 символов", "")
			return
		}
		namePtr = &trimmed
	}
	d, err := s.structure.UpdateDormitory(r.Context(), id, namePtr, body.IsActive)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Общежитие не найдено", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Общежитие с таким названием уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления общежития", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "dormitory", &d.ID, nil, map[string]any{"name": d.Name, "is_active": d.IsActive})
	httpserver.WriteJSON(w, http.StatusOK, gen.Dormitory{Id: d.ID, Name: d.Name, IsActive: d.IsActive})
}

func (s *Server) DeleteDormitory(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.DeleteDormitoryParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	err := s.structure.DeleteDormitory(r.Context(), id)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Общежитие не найдено", "")
		return
	}
	if errors.Is(err, structure.ErrDormitoryInUse) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Нельзя удалить общежитие — в нём числятся студенты. Открепите студентов или отключите общежитие", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления общежития", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "dormitory", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) TransferDormitoryStudents(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.TransferDormitoryStudentsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.TransferDormitoryStudentsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var targetID *uuid.UUID
	if body.TargetDormitoryId != nil {
		uid := uuid.UUID(*body.TargetDormitoryId)
		targetID = &uid
	}
	clearRoom := body.ClearRoom != nil && *body.ClearRoom
	moved, err := s.structure.TransferDormitoryStudents(r.Context(), id, targetID, clearRoom)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Общежитие не найдено", "")
		return
	}
	if errors.Is(err, structure.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Целевое общежитие совпадает с исходным", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка перевода жильцов общежития", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "transferred", "dormitory", &id, nil, map[string]any{
		"moved_count":         moved,
		"target_dormitory_id": targetID,
	})
	httpserver.WriteJSON(w, http.StatusOK, gen.TransferDormitoryStudentsResponse{MovedCount: moved})
}

func (s *Server) GetStudyGroup(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsRead)
	if !ok {
		return
	}
	g, err := s.structure.GetStudyGroup(r.Context(), id)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения группы", "")
		return
	}
	if !s.canAccessGroup(r.Context(), claims, g.ID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к этой группе", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapStudyGroup(g))
}

func (s *Server) ListStudyGroupNameHistory(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsRead)
	if !ok {
		return
	}
	g, err := s.structure.GetStudyGroup(r.Context(), id)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения группы", "")
		return
	}
	if !s.canAccessGroup(r.Context(), claims, g.ID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к этой группе", "")
		return
	}
	entries, err := s.structure.ListStudyGroupNameHistory(r.Context(), id)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения истории названий группы", "")
		return
	}
	out := make([]gen.GroupNameHistoryEntry, 0, len(entries))
	for _, entry := range entries {
		var toDate *openapi_types.Date
		if entry.ToDate != nil {
			d := toOpenAPIDate(*entry.ToDate)
			toDate = &d
		}
		out = append(out, gen.GroupNameHistoryEntry{
			Id:       entry.ID,
			GroupId:  entry.GroupID,
			Name:     entry.Name,
			FromDate: toOpenAPIDate(entry.FromDate),
			ToDate:   toDate,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) UpdateAcademicYear(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateAcademicYearParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateAcademicYearRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var namePtr *string
	if body.Name != nil {
		trimmed := strings.TrimSpace(*body.Name)
		if len(trimmed) < 4 {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Название учебного года должно быть не короче 4 символов", "")
			return
		}
		namePtr = &trimmed
	}
	var startsAt, endsAt *time.Time
	if body.StartsAt != nil {
		t := body.StartsAt.Time
		startsAt = &t
	}
	if body.EndsAt != nil {
		t := body.EndsAt.Time
		endsAt = &t
	}
	y, err := s.structure.UpdateAcademicYear(r.Context(), id, namePtr, body.StartYear, startsAt, endsAt, body.IsCurrent)
	if errors.Is(err, structure.ErrInvalidDates) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_dates", "Дата окончания должна быть позже даты начала", "")
		return
	}
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Учебный год не найден", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Учебный год с таким названием уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления учебного года", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "academic_year", &y.ID, nil, map[string]any{"name": y.Name, "is_current": y.IsCurrent})
	httpserver.WriteJSON(w, http.StatusOK, gen.AcademicYear{
		Id:        y.ID,
		Name:      y.Name,
		StartYear: y.StartYear,
		StartsAt:  toOpenAPIDate(y.StartsAt),
		EndsAt:    toOpenAPIDate(y.EndsAt),
		IsCurrent: y.IsCurrent,
	})
}

func (s *Server) DeleteAcademicYear(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.DeleteAcademicYearParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	err := s.structure.DeleteAcademicYear(r.Context(), id)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Учебный год не найден", "")
		return
	}
	if errors.Is(err, structure.ErrCannotDeleteCurrent) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Нельзя удалить текущий учебный год — сначала выберите другой год текущим", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления учебного года", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "academic_year", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) PreviewRolloverAcademicYear(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite); !ok {
		return
	}
	var body gen.RolloverPreviewRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AcademicYearId == uuid.Nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Укажите academic_year_id", "")
		return
	}
	maxCourse := 0
	if body.MaxCourse != nil {
		maxCourse = *body.MaxCourse
	}
	res, err := s.structure.PreviewRolloverAcademicYear(r.Context(), body.AcademicYearId, maxCourse)
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Учебный год не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка предпросмотра перевода", "")
		return
	}
	items := make([]gen.RolloverPreviewItem, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, gen.RolloverPreviewItem{
			GroupId:       it.GroupID,
			FacultyName:   it.FacultyName,
			CurrentName:   it.CurrentName,
			ProposedName:  it.ProposedName,
			CurrentCourse: it.CurrentCourse,
			NextCourse:    it.NextCourse,
			DurationYears: it.DurationYears,
			Action:        gen.RolloverAction(it.Action),
			StudentsCount: it.StudentsCount,
			HasConflict:   it.HasConflict,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.RolloverPreviewResponse{
		AcademicYearId:   res.AcademicYearID,
		AcademicYearName: res.AcademicYearName,
		MaxCourse:        res.MaxCourse,
		Items:            items,
	})
}

func (s *Server) RolloverAcademicYear(w http.ResponseWriter, r *http.Request, _ gen.RolloverAcademicYearParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.RolloverAcademicYearRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.AcademicYearId == uuid.Nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Укажите academic_year_id", "")
		return
	}
	maxCourse := 0
	if body.MaxCourse != nil {
		maxCourse = *body.MaxCourse
	}
	var overrides map[uuid.UUID]string
	if body.Overrides != nil && len(*body.Overrides) > 0 {
		overrides = make(map[uuid.UUID]string, len(*body.Overrides))
		for _, ov := range *body.Overrides {
			overrides[ov.GroupId] = ov.NewName
		}
	}
	var actionOverrides map[uuid.UUID]string
	if body.ActionOverrides != nil && len(*body.ActionOverrides) > 0 {
		actionOverrides = make(map[uuid.UUID]string, len(*body.ActionOverrides))
		for _, aov := range *body.ActionOverrides {
			actionOverrides[aov.GroupId] = string(aov.Action)
		}
	}
	var groupIDs []uuid.UUID
	hasGroupFilter := body.GroupIds != nil
	if hasGroupFilter {
		groupIDs = append([]uuid.UUID(nil), (*body.GroupIds)...)
	}
	res, err := s.structure.RolloverAcademicYearWithOptions(r.Context(), body.AcademicYearId, structure.RolloverOptions{
		MaxCourse:       maxCourse,
		Overrides:       overrides,
		ActionOverrides: actionOverrides,
		GroupIDs:        groupIDs,
		HasGroupFilter:  hasGroupFilter,
	})
	if errors.Is(err, structure.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Учебный год не найден", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Конфликт названия группы при переходе учебного года", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка перевода на новый учебный год", "")
		return
	}
	s.recordAudit(r, actorID, "rollover", "academic_year", &body.AcademicYearId, map[string]any{
		"academic_year_name": res.AcademicYearName,
		"groups_promoted":    res.GroupsPromoted,
		"groups_graduated":   res.GroupsGraduated,
		"students_graduated": res.StudentsGraduated,
	})
	httpserver.WriteJSON(w, http.StatusOK, gen.RolloverAcademicYearResponse{
		AcademicYearId:    res.AcademicYearID,
		AcademicYearName:  res.AcademicYearName,
		GroupsPromoted:    res.GroupsPromoted,
		GroupsGraduated:   res.GroupsGraduated,
		StudentsGraduated: res.StudentsGraduated,
	})
}

func (s *Server) UpsertAcademicCalendarDay(w http.ResponseWriter, r *http.Request, _ gen.UpsertAcademicCalendarDayParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpsertAcademicCalendarDayRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	day, err := s.calendar.UpsertDay(r.Context(), calendar.Day{
		Date:         body.Date.Time,
		DayType:      string(body.DayType),
		IsWorkingDay: body.IsWorkingDay,
		Title:        body.Title,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сохранения дня календаря", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "updated", "academic_calendar", nil, nil, map[string]any{"date": day.Date.Format("2006-01-02"), "day_type": day.DayType})
	httpserver.WriteJSON(w, http.StatusOK, gen.AcademicCalendarDay{
		Date:         toOpenAPIDate(day.Date),
		DayType:      gen.CalendarDayType(day.DayType),
		IsWorkingDay: day.IsWorkingDay,
		Title:        day.Title,
	})
}

func (s *Server) DeleteAcademicCalendarDay(w http.ResponseWriter, r *http.Request, date openapi_types.Date, _ gen.DeleteAcademicCalendarDayParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermCalendarWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	err := s.calendar.DeleteDay(r.Context(), date.Time)
	if errors.Is(err, calendar.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "День календаря не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления дня календаря", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "academic_calendar", nil, map[string]string{"date": date.Format("2006-01-02")})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) ListStudentGroupHistory(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsRead)
	if !ok {
		return
	}
	st, err := s.students.Get(r.Context(), id)
	if errors.Is(err, students.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Студент не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения студента", "")
		return
	}
	if !s.canAccessGroup(r.Context(), claims, st.GroupID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студенту другого факультета", "")
		return
	}
	items, err := s.students.ListGroupHistory(r.Context(), id)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения истории групп студента", "")
		return
	}
	out := make([]gen.StudentGroupHistoryEntry, 0, len(items))
	for _, h := range items {
		var toDate *openapi_types.Date
		if h.ToDate != nil {
			d := toOpenAPIDate(*h.ToDate)
			toDate = &d
		}
		out = append(out, gen.StudentGroupHistoryEntry{
			Id:        h.ID,
			StudentId: h.StudentID,
			GroupId:   h.GroupID,
			GroupName: h.GroupName,
			FromDate:  toOpenAPIDate(h.FromDate),
			ToDate:    toDate,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateReportType(w http.ResponseWriter, r *http.Request, _ gen.CreateReportTypeParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.CreateReportTypeRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var weekdays []int16
	if body.Weekdays != nil {
		var wErr error
		weekdays, wErr = parseWeekdays(*body.Weekdays)
		if wErr != nil {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Некорректный день недели", wErr.Error())
			return
		}
	}
	rt, err := s.reports.CreateType(r.Context(), reports.CreateReportTypeInput{
		Code:                body.Code,
		Name:                body.Name,
		FacultyID:           body.FacultyId,
		ByShift:             body.ByShift != nil && *body.ByShift,
		DormitoryOnly:       body.DormitoryOnly != nil && *body.DormitoryOnly,
		RequiresTitle:       body.RequiresTitle != nil && *body.RequiresTitle,
		ExpectedDaily:       body.ExpectedDaily != nil && *body.ExpectedDaily,
		DueTime:             body.DueTime,
		Weekdays:            weekdays,
		SortOrder:           derefInt(body.SortOrder, 0),
		AllowMultiplePerDay: body.AllowMultiplePerDay != nil && *body.AllowMultiplePerDay,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Ошибка создания типа отчёта", err.Error())
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "report_type", &rt.ID, nil, map[string]any{"code": rt.Code, "name": rt.Name})
	httpserver.WriteJSON(w, http.StatusCreated, mapManageReportType(rt))
}
