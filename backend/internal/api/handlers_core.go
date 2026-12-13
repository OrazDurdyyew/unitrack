package api

import (
	"encoding/json"
	"errors"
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
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

// --- Users ---

func (s *Server) ListUsers(w http.ResponseWriter, r *http.Request, params gen.ListUsersParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	hasUsersRead := platformauth.HasPermission(claims.Role, platformauth.PermUsersRead)
	hasCuratorsAssign := platformauth.HasPermission(claims.Role, platformauth.PermCuratorsAssign)
	if !hasUsersRead && !hasCuratorsAssign {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав для просмотра пользователей", "")
		return
	}

	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)
	var roleFilter *platformauth.Role
	if params.Role != nil {
		v := platformauth.Role(*params.Role)
		roleFilter = &v
	}
	facultyID := params.FacultyId
	if !hasUsersRead {
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.UserListResponse{Items: []gen.User{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		if facultyID != nil && *facultyID != *fid {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к пользователям другого факультета", "")
			return
		}
		facultyID = fid
	}
	var queryText string
	if params.Q != nil {
		queryText = strings.TrimSpace(*params.Q)
	}

	items, hasMore, err := s.users.ListFiltered(r.Context(), users.ListFilter{
		Role:      roleFilter,
		FacultyID: facultyID,
		IsActive:  params.IsActive,
		Query:     queryText,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователей", "")
		return
	}
	out := make([]gen.User, 0, len(items))
	for _, u := range items {
		out = append(out, mapUser(u))
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.UserListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}

func (s *Server) CreateUser(w http.ResponseWriter, r *http.Request, _ gen.CreateUserParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	var body gen.CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if !platformauth.CanManageRole(claims.Role, platformauth.Role(body.Role)) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Назначать администраторов может только администратор", "")
		return
	}
	mustChange := true
	if body.MustChangePassword != nil {
		mustChange = *body.MustChangePassword
	}
	u, err := s.users.Create(r.Context(), users.CreateInput{
		Username:           body.Username,
		FullName:           body.FullName,
		Role:               platformauth.Role(body.Role),
		FacultyID:          body.FacultyId,
		Password:           body.Password,
		MustChangePassword: mustChange,
	})
	if errors.Is(err, users.ErrUsernameTaken) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "username_taken", "Логин уже занят", "")
		return
	}
	if errors.Is(err, users.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания пользователя", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, mapUser(u))
}

func (s *Server) GetUser(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersRead); !ok {
		return
	}
	u, err := s.users.Get(r.Context(), id)
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователя", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapUser(u))
}

func (s *Server) UpdateUser(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateUserParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	var body gen.UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	target, err := s.users.Get(r.Context(), id)
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователя", "")
		return
	}
	if !platformauth.CanManageRole(claims.Role, target.Role) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Изменять администраторов может только администратор", "")
		return
	}
	if claims.Subject == id.String() && body.IsActive != nil && !*body.IsActive {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "cannot_deactivate_self", "Нельзя деактивировать собственную учётную запись", "")
		return
	}
	var rolePtr *platformauth.Role
	if body.Role != nil {
		rr := platformauth.Role(*body.Role)
		if !platformauth.CanManageRole(claims.Role, rr) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Назначать роль администратора может только администратор", "")
			return
		}
		rolePtr = &rr
	}
	var facultyPtr **uuid.UUID
	if body.FacultyId != nil {
		f := body.FacultyId
		facultyPtr = &f
	}
	u, err := s.users.Update(r.Context(), id, users.UpdateInput{
		FullName:  body.FullName,
		Role:      rolePtr,
		FacultyID: facultyPtr,
		IsActive:  body.IsActive,
	})
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if errors.Is(err, users.ErrLastActiveAdmin) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "last_active_admin", "Нельзя деактивировать или разжаловать последнего активного администратора", "")
		return
	}
	if errors.Is(err, users.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления пользователя", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapUser(u))
}

func (s *Server) ChangeUserPassword(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.ChangeUserPasswordParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	isSelf := claims.Subject == id.String()
	if !isSelf && !platformauth.HasPermission(claims.Role, platformauth.PermUsersWrite) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав для смены пароля другого пользователя", "")
		return
	}
	target, err := s.users.Get(r.Context(), id)
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователя", "")
		return
	}
	if !isSelf && !platformauth.CanManageRole(claims.Role, target.Role) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Сбрасывать пароль администратора может только администратор", "")
		return
	}
	var body gen.ChangePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	mustChange := false
	if isSelf {
		currentPwd := ""
		if body.CurrentPassword != nil {
			currentPwd = *body.CurrentPassword
		}
		err = s.users.ChangeSelfPassword(r.Context(), id, currentPwd, body.NewPassword)
	} else {
		if body.MustChangePassword != nil {
			mustChange = *body.MustChangePassword
		}
		err = s.users.ChangePassword(r.Context(), id, body.NewPassword, mustChange)
	}
	if errors.Is(err, users.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Пользователь не найден", "")
		return
	}
	if errors.Is(err, users.ErrInvalidCurrentPassword) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_current_password", "Неверный текущий пароль", "")
		return
	}
	if errors.Is(err, users.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка смены пароля", "")
		return
	}
	if actorID := claimsUserID(claims); actorID != uuid.Nil {
		s.recordAudit(r, actorID, "password_changed", "user", &id, map[string]bool{"self": isSelf})
	}
	w.WriteHeader(http.StatusNoContent)
}

func mapUser(u users.User) gen.User {
	return gen.User{
		Id:                 u.ID,
		Username:           u.Username,
		FullName:           u.FullName,
		Role:               gen.UserRole(u.Role),
		FacultyId:          u.FacultyID,
		IsActive:           u.IsActive,
		MustChangePassword: u.MustChangePassword,
		CreatedAt:          u.CreatedAt,
		UpdatedAt:          u.UpdatedAt,
	}
}

// --- Structure ---

func mapFaculty(f structure.Faculty) gen.Faculty {
	return gen.Faculty{
		Id:                   f.ID,
		Code:                 f.Code,
		Name:                 f.Name,
		IsActive:             f.IsActive,
		DormitoryCheckMode:   f.DormitoryCheckMode,
		DefaultDurationYears: f.DefaultDurationYears,
	}
}

func (s *Server) ListFaculties(w http.ResponseWriter, r *http.Request, params gen.ListFacultiesParams) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.structure.ListFacultiesFiltered(r.Context(), params.IsActive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения факультетов", "")
		return
	}
	out := make([]gen.Faculty, 0, len(items))
	for _, f := range items {
		out = append(out, mapFaculty(f))
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateFaculty(w http.ResponseWriter, r *http.Request, _ gen.CreateFacultyParams) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermStructureWrite); !ok {
		return
	}
	var body gen.CreateFacultyRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	f, err := s.structure.CreateFacultyWithOptions(r.Context(), body.Code, body.Name, body.DormitoryCheckMode, body.DefaultDurationYears)
	if errors.Is(err, structure.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректные параметры факультета", "")
		return
	}
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Факультет уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания факультета", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, mapFaculty(f))
}

func (s *Server) ListStudyGroups(w http.ResponseWriter, r *http.Request, params gen.ListStudyGroupsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsRead)
	if !ok {
		return
	}
	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)
	scope := platformauth.ScopeForRole(claims.Role)
	facultyID := params.FacultyId
	curatorID := params.CuratorId

	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.StudyGroupListResponse{Items: []gen.StudyGroup{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		if facultyID != nil && *facultyID != *fid {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к группам другого факультета", "")
			return
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		if facultyID != nil {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к фильтру факультетов", "")
			return
		}
		uid := claimsUserID(claims)
		curatorID = &uid
	case platformauth.ScopeAll:
	}

	var shiftFilter *string
	if params.Shift != nil {
		v := string(*params.Shift)
		shiftFilter = &v
	}
	var statusFilter *string
	if params.Status != nil {
		v := string(*params.Status)
		statusFilter = &v
	}
	var queryText string
	if params.Q != nil {
		queryText = strings.TrimSpace(*params.Q)
	}

	items, hasMore, err := s.structure.ListStudyGroupsFiltered(r.Context(), structure.StudyGroupFilter{
		FacultyID: facultyID,
		CuratorID: curatorID,
		Shift:     shiftFilter,
		Status:    statusFilter,
		Query:     queryText,
		Limit:     limit,
		Offset:    offset,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения групп", "")
		return
	}
	out := make([]gen.StudyGroup, 0, len(items))
	for _, g := range items {
		out = append(out, mapStudyGroup(g))
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.StudyGroupListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}

// --- Students ---

func (s *Server) ListStudents(w http.ResponseWriter, r *http.Request, params gen.ListStudentsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsRead)
	if !ok {
		return
	}
	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)

	facultyID := params.FacultyId
	scope := platformauth.ScopeForRole(claims.Role)
	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.StudentListResponse{Items: []gen.Student{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		if facultyID != nil && *facultyID != *fid {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студентам другого факультета", "")
			return
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		if facultyID != nil {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студентам факультета", "")
			return
		}
	case platformauth.ScopeAll:
	}

	allowedMap, allowedIDs, err := s.allowedGroupIDs(r.Context(), claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
		return
	}
	if params.GroupId != nil && allowedMap != nil {
		if _, ok := allowedMap[*params.GroupId]; !ok {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студентам этой группы", "")
			return
		}
	}
	if allowedMap != nil && len(allowedIDs) == 0 {
		httpserver.WriteJSON(w, http.StatusOK, gen.StudentListResponse{Items: []gen.Student{}, Page: gen.PageInfo{HasMore: false}})
		return
	}

	var status *string
	if params.Status != nil {
		v := string(*params.Status)
		status = &v
	}
	items, hasMore, err := s.students.ListFiltered(r.Context(), students.ListFilter{
		FacultyID:        facultyID,
		GroupID:          params.GroupId,
		GroupIDs:         allowedIDs,
		FilterByGroupIDs: allowedMap != nil,
		Status:           status,
		LivesInDormitory: params.LivesInDormitory,
		Query:            params.Q,
		Limit:            limit,
		Offset:           offset,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения студентов", "")
		return
	}
	out := make([]gen.Student, 0, len(items))
	for _, st := range items {
		out = append(out, mapStudentScoped(st, allowedMap))
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.StudentListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}

func (s *Server) CreateStudent(w http.ResponseWriter, r *http.Request, _ gen.CreateStudentParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.CreateStudentRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	allowedMap, _, err := s.allowedGroupIDs(r.Context(), claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
		return
	}
	if allowedMap != nil {
		if _, ok := allowedMap[body.GroupId]; !ok {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанной группе", "")
			return
		}
	}
	isLeader := false
	if body.IsGroupLeader != nil {
		isLeader = *body.IsGroupLeader
	}
	var customFields map[string]any
	if body.CustomFields != nil {
		customFields = *body.CustomFields
	}
	if s.settings != nil {
		if vErr := s.settings.ValidateCustomFieldValues(r.Context(), "student", customFields, true); errors.Is(vErr, settings.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации дополнительных полей", vErr.Error())
			return
		} else if vErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки дополнительных полей", "")
			return
		}
	}
	st, err := s.students.Create(r.Context(), students.CreateInput{
		FullName:          body.FullName,
		StudentCardNumber: body.StudentCardNumber,
		GroupID:           body.GroupId,
		IsGroupLeader:     isLeader,
		DormitoryID:       body.DormitoryId,
		DormitoryRoom:     body.DormitoryRoom,
		Phone:             body.Phone,
		CustomFields:      customFields,
	})
	if errors.Is(err, students.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Номер студенческого уже занят", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания студента", "")
		return
	}
	s.recordAudit(r, actorID, "created", "student", &st.ID, map[string]string{"full_name": st.FullName})
	httpserver.WriteJSON(w, http.StatusCreated, mapStudentScoped(st, allowedMap))
}

func (s *Server) GetStudent(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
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
	allowedMap, _, err := s.allowedGroupIDs(r.Context(), claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
		return
	}
	if allowedMap != nil {
		if _, ok := allowedMap[st.GroupID]; !ok {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к студенту другого факультета или группы", "")
			return
		}
	}
	// Просмотр карточки студента фиксируется в аудите (§4.1, §4.9).
	if actorID, err := uuid.Parse(claims.Subject); err == nil {
		entID := st.ID
		s.recordAudit(r, actorID, "student_viewed", "student", &entID, nil)
	}
	httpserver.WriteJSON(w, http.StatusOK, mapStudentScoped(st, allowedMap))
}

func (s *Server) DeleteStudent(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, params gen.DeleteStudentParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	st, err := s.students.Get(r.Context(), id)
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
		if _, allowed := allowedMap[st.GroupID]; !allowed {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к удалению студента другой группы или факультета", "")
			return
		}
	}

	comment := strings.TrimSpace(derefString(params.Comment))
	deleteDetails := map[string]any{}
	if comment != "" {
		deleteDetails["comment"] = comment
	}

	if s.settings != nil {
		removalReasons, rErr := s.settings.ListStudentRemovalReasons(r.Context())
		if rErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения причин удаления студентов", "")
			return
		}
		if len(removalReasons) > 0 {
			if params.ReasonId == nil {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Необходимо выбрать причину удаления студента", "")
				return
			}
			var matched *settings.StudentRemovalReason
			for i := range removalReasons {
				if removalReasons[i].ID == *params.ReasonId {
					matched = &removalReasons[i]
					break
				}
			}
			if matched == nil {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Выбранная причина удаления не найдена", "")
				return
			}
			if matched.RequiresComment && comment == "" {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Для выбранной причины необходимо указать комментарий или основание", "")
				return
			}
			deleteDetails["reason_id"] = matched.ID
			deleteDetails["reason_code"] = matched.Code
			deleteDetails["reason_name"] = matched.Name
		}
	}

	deleted, err := s.students.Delete(r.Context(), id)
	if errors.Is(err, students.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Студент не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления студента", "")
		return
	}

	oldSnapshot := map[string]any{
		"full_name":           deleted.FullName,
		"student_card_number": deleted.StudentCardNumber,
		"group_id":            deleted.GroupID,
		"dormitory_id":        deleted.DormitoryID,
		"dormitory_room":      deleted.DormitoryRoom,
		"status":              deleted.Status,
	}
	_ = s.audit.RecordWithDevice(r.Context(), actorID, requestDeviceInfo(r), "deleted", "student", &deleted.ID, oldSnapshot, deleteDetails)
	w.WriteHeader(http.StatusNoContent)
}

// --- Reasons & Calendar & Analytics ---

func (s *Server) ListAbsenceReasons(w http.ResponseWriter, r *http.Request, params gen.ListAbsenceReasonsParams) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	includeInactive := params.IncludeInactive != nil && *params.IncludeInactive
	items, err := s.reasons.List(r.Context(), includeInactive)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения причин отсутствия", "")
		return
	}
	out := make([]gen.AbsenceReason, 0, len(items))
	for _, item := range items {
		out = append(out, gen.AbsenceReason{
			Id:               item.ID,
			Code:             item.Code,
			Name:             item.Name,
			RequiresDocument: item.RequiresDocument,
			RequiresComment:  item.RequiresComment,
			CountsAsAbsence:  item.CountsAsAbsence,
			IsActive:         item.IsActive,
			SortOrder:        item.SortOrder,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) CreateAbsenceReason(w http.ResponseWriter, r *http.Request, _ gen.CreateAbsenceReasonParams) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermReasonsWrite); !ok {
		return
	}
	var body gen.CreateAbsenceReasonRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	sortOrder := 100
	if body.SortOrder != nil {
		sortOrder = *body.SortOrder
	}
	item, err := s.reasons.Create(r.Context(), reasons.AbsenceReason{
		Code:             body.Code,
		Name:             body.Name,
		RequiresDocument: body.RequiresDocument,
		RequiresComment:  body.RequiresComment,
		CountsAsAbsence:  body.CountsAsAbsence,
		SortOrder:        sortOrder,
	})
	if errors.Is(err, reasons.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Причина с таким кодом уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания причины", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, gen.AbsenceReason{
		Id:               item.ID,
		Code:             item.Code,
		Name:             item.Name,
		RequiresDocument: item.RequiresDocument,
		RequiresComment:  item.RequiresComment,
		CountsAsAbsence:  item.CountsAsAbsence,
		IsActive:         item.IsActive,
		SortOrder:        item.SortOrder,
	})
}

func (s *Server) GetAcademicCalendar(w http.ResponseWriter, r *http.Request, params gen.GetAcademicCalendarParams) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.calendar.ListRange(r.Context(), params.From.Time, params.To.Time)
	if errors.Is(err, calendar.ErrInvalidRange) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_range", "Некорректный интервал дат", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения календаря", "")
		return
	}
	out := make([]gen.AcademicCalendarDay, 0, len(items))
	for _, d := range items {
		out = append(out, gen.AcademicCalendarDay{
			Date:         toOpenAPIDate(d.Date),
			DayType:      gen.CalendarDayType(d.DayType),
			IsWorkingDay: d.IsWorkingDay,
			Title:        d.Title,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) GetTodayAnalytics(w http.ResponseWriter, r *http.Request, params gen.GetTodayAnalyticsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	date := s.institutionTodayUTC(r.Context())
	if params.Date != nil {
		date = time.Date(params.Date.Year(), params.Date.Month(), params.Date.Day(), 0, 0, 0, 0, time.UTC)
	}

	facultyID, groupIDs, empty, ok := s.resolveAnalyticsScope(w, r, claims, params.FacultyId)
	if !ok {
		return
	}
	if empty {
		httpserver.WriteJSON(w, http.StatusOK, gen.TodayAnalyticsResponse{
			Date:         toOpenAPIDate(date),
			IsWorkingDay: date.Weekday() != time.Sunday,
			DayType:      "working",
			ByFaculty:    []gen.FacultyAttendanceRow{},
		})
		return
	}

	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	summary, err := s.analytics.TodayWithOptions(r.Context(), date, facultyID, includeDrafts, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка построения сводки", "")
		return
	}
	byFaculty := make([]gen.FacultyAttendanceRow, 0, len(summary.ByFaculty))
	for _, row := range summary.ByFaculty {
		byFaculty = append(byFaculty, gen.FacultyAttendanceRow{
			FacultyId:         row.FacultyID,
			FacultyName:       row.FacultyName,
			TotalStudents:     row.TotalStudents,
			PresentCount:      row.PresentCount,
			AbsentCount:       row.AbsentCount,
			LateCount:         row.LateCount,
			AttendancePercent: float32(row.AttendancePercent),
			ReportsExpected:   row.ReportsExpected,
			ReportsSubmitted:  row.ReportsSubmitted,
			ReportsApproved:   row.ReportsApproved,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.TodayAnalyticsResponse{
		Date:                 toOpenAPIDate(summary.Date),
		IsWorkingDay:         summary.IsWorkingDay,
		DayType:              summary.DayType,
		IsPreliminary:        summary.IsPreliminary,
		AttendancePercent:    float32(summary.AttendancePercent),
		TotalStudents:        summary.TotalStudents,
		AbsentCount:          summary.AbsentCount,
		LateCount:            summary.LateCount,
		PendingApprovalCount: summary.PendingApprovalCount,
		MissingReportsCount:  summary.MissingReportsCount,
		ByFaculty:            byFaculty,
	})
}

func (s *Server) ListNotifications(w http.ResponseWriter, r *http.Request, params gen.ListNotificationsParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	uid, err := uuid.Parse(claims.Subject)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Некорректный субъект токена", "")
		return
	}
	unreadOnly := params.UnreadOnly != nil && *params.UnreadOnly
	items, unread, err := s.notifications.ListForUser(r.Context(), uid, unreadOnly, 50)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения уведомлений", "")
		return
	}
	out := make([]gen.Notification, 0, len(items))
	for _, n := range items {
		out = append(out, gen.Notification{
			Id:         n.ID,
			EventType:  n.EventType,
			Title:      n.Title,
			Body:       n.Body,
			EntityType: n.EntityType,
			EntityId:   n.EntityID,
			IsRead:     n.IsRead,
			CreatedAt:  n.CreatedAt,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.NotificationListResponse{Items: out, UnreadCount: unread})
}

func (s *Server) ListAuditLog(w http.ResponseWriter, r *http.Request, params gen.ListAuditLogParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAuditRead)
	if !ok {
		return
	}
	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)

	var facultyID *uuid.UUID
	scope := platformauth.ScopeForRole(claims.Role)
	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.AuditLogListResponse{Items: []gen.AuditLogEntry{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		httpserver.WriteJSON(w, http.StatusOK, gen.AuditLogListResponse{Items: []gen.AuditLogEntry{}, Page: gen.PageInfo{HasMore: false}})
		return
	case platformauth.ScopeAll:
	}

	items, hasMore, err := s.audit.ListScopedPaginated(r.Context(), params.EntityType, facultyID, limit, offset)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения аудита", "")
		return
	}
	out := make([]gen.AuditLogEntry, 0, len(items))
	for _, e := range items {
		out = append(out, gen.AuditLogEntry{
			Id:         e.ID,
			ActorId:    e.ActorID,
			ActorName:  e.ActorName,
			DeviceInfo: e.DeviceInfo,
			Action:     e.Action,
			EntityType: e.EntityType,
			EntityId:   e.EntityID,
			OldValue:   e.OldValueText,
			NewValue:   e.NewValueText,
			CreatedAt:  e.CreatedAt,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.AuditLogListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}
