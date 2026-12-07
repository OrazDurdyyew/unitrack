package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

const maxImportUploadBytes = 16 << 20

// RegisterExtraRoutes регистрирует дополнительные маршруты админ-конфигурации (ADR 0015).
func (s *Server) RegisterExtraRoutes(r chi.Router) {
	s.registerAdminConfigRoutes(r)
}

func decodeImportRequest(r *http.Request) ([]byte, *uuid.UUID, error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxImportUploadBytes); err != nil {
			return nil, nil, fmt.Errorf("ошибка чтения файла: %w", err)
		}
		var groupID *uuid.UUID
		if rawGID := strings.TrimSpace(r.FormValue("group_id")); rawGID != "" {
			parsed, err := uuid.Parse(rawGID)
			if err != nil {
				return nil, nil, fmt.Errorf("некорректный group_id: %w", err)
			}
			groupID = &parsed
		}
		file, _, err := r.FormFile("file")
		if err != nil {
			return nil, nil, fmt.Errorf("файл не передан: %w", err)
		}
		defer func() { _ = file.Close() }()
		data, err := io.ReadAll(io.LimitReader(file, maxImportUploadBytes))
		return data, groupID, err
	}
	var payload gen.ImportPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		return nil, nil, err
	}
	var groupID *uuid.UUID
	if payload.GroupId != nil {
		id := uuid.UUID(*payload.GroupId)
		groupID = &id
	}
	if payload.XlsxBase64 != nil && *payload.XlsxBase64 != "" {
		data, err := base64.StdEncoding.DecodeString(*payload.XlsxBase64)
		return data, groupID, err
	}
	if payload.Csv != nil {
		return []byte(*payload.Csv), groupID, nil
	}
	return nil, nil, fmt.Errorf("пустое тело импорта")
}

func toImportRowErrors(in []imports.RowError) []gen.ImportRowError {
	out := make([]gen.ImportRowError, 0, len(in))
	for _, e := range in {
		out = append(out, gen.ImportRowError{
			Row:     e.Row,
			Field:   e.Field,
			Message: e.Message,
		})
	}
	return out
}

func (s *Server) DownloadImportTemplate(w http.ResponseWriter, r *http.Request, kind gen.ImportKind) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	var tplKind imports.Kind
	var filename string
	switch kind {
	case gen.Students:
		tplKind = imports.KindStudents
		filename = "unitrack-students-template.xlsx"
	case gen.Groups:
		tplKind = imports.KindGroups
		filename = "unitrack-groups-template.xlsx"
	case gen.Users:
		tplKind = imports.KindUsers
		filename = "unitrack-users-template.xlsx"
	default:
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Шаблон импорта не найден", "")
		return
	}
	data, err := imports.TemplateXLSX(tplKind)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка генерации шаблона", "")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) PreviewImport(w http.ResponseWriter, r *http.Request, kind gen.ImportKind) {
	switch kind {
	case gen.Students:
		claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
		if !ok {
			return
		}
		res, ok := s.parseAndValidateStudents(w, r, claims)
		if !ok {
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:      gen.Students,
			TotalRows: res.TotalRows,
			ValidRows: res.ValidRows,
			Errors:    toImportRowErrors(res.Errors),
		})
	case gen.Groups:
		claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
		if !ok {
			return
		}
		res, _, _, ok := s.parseAndValidateGroups(w, r, claims)
		if !ok {
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:      gen.Groups,
			TotalRows: res.TotalRows,
			ValidRows: res.ValidRows,
			Errors:    toImportRowErrors(res.Errors),
		})
	case gen.Users:
		claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
		if !ok {
			return
		}
		res, _, ok := s.parseAndValidateUsers(w, r, claims)
		if !ok {
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:      gen.Users,
			TotalRows: res.TotalRows,
			ValidRows: res.ValidRows,
			Errors:    toImportRowErrors(res.Errors),
		})
	default:
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Неизвестный вид импорта", "")
	}
}

func (s *Server) ApplyImport(w http.ResponseWriter, r *http.Request, kind gen.ImportKind, _ gen.ApplyImportParams) {
	switch kind {
	case gen.Students:
		s.applyStudentImport(w, r)
	case gen.Groups:
		s.applyGroupImport(w, r)
	case gen.Users:
		s.applyUserImport(w, r)
	default:
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Неизвестный вид импорта", "")
	}
}

func (s *Server) applyStudentImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	res, ok := s.parseAndValidateStudents(w, r, claims)
	if !ok {
		return
	}
	groupMap, _ := s.groupNameMap(r, claims)
	dormMap, _ := s.dormitoryNameMap(r)

	created := 0
	skipped := 0
	for _, st := range res.Students {
		gid, exists := groupMap[strings.ToLower(st.GroupName)]
		if !exists {
			skipped++
			continue
		}
		var phone, room *string
		if st.Phone != "" {
			p := st.Phone
			phone = &p
		}
		var dormID *uuid.UUID
		if st.DormitoryName != "" {
			if did, found := dormMap[strings.ToLower(st.DormitoryName)]; found {
				dormID = &did
				if st.DormitoryRoom != "" {
					rm := st.DormitoryRoom
					room = &rm
				}
			}
		}
		cardNumber := st.StudentCardNumber
		if st.AutoCard {
			cardNumber = fmt.Sprintf("ST-%s-%03d", strings.ToUpper(uuid.NewString()[:8]), st.RowNumber)
		}
		if _, err := s.students.Create(r.Context(), students.CreateInput{
			FullName:          st.FullName,
			StudentCardNumber: cardNumber,
			GroupID:           gid,
			DormitoryID:       dormID,
			DormitoryRoom:     room,
			Phone:             phone,
		}); err != nil {
			skipped++
			continue
		}
		created++
	}
	s.recordAudit(r, actorID, "created", "student_import", nil, map[string]int{"created": created, "skipped": skipped})
	httpserver.WriteJSON(w, http.StatusOK, gen.ImportApplyResponse{
		CreatedCount: created,
		SkippedCount: skipped,
		Errors:       toImportRowErrors(res.Errors),
	})
}

func (s *Server) parseAndValidateStudents(w http.ResponseWriter, r *http.Request, claims platformauth.Claims) (imports.PreviewResult, bool) {
	raw, targetGroupID, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return imports.PreviewResult{}, false
	}
	var defaultGroupName string
	if targetGroupID != nil {
		targetGroup, gErr := s.structure.GetStudyGroup(r.Context(), *targetGroupID)
		if errors.Is(gErr, structure.ErrNotFound) {
			httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
			return imports.PreviewResult{}, false
		}
		if gErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения целевой группы", "")
			return imports.PreviewResult{}, false
		}
		if !s.canAccessGroup(r.Context(), claims, targetGroup.ID) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанной группе", "")
			return imports.PreviewResult{}, false
		}
		defaultGroupName = targetGroup.Name
	}
	rows, err := imports.ParseTable(raw)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", err.Error(), "")
		return imports.PreviewResult{}, false
	}
	res := imports.ParseStudentRowsWithDefault(rows, defaultGroupName)
	groupMap, err := s.groupNameMap(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения групп", "")
		return imports.PreviewResult{}, false
	}
	dormMap, err := s.dormitoryNameMap(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения общежитий", "")
		return imports.PreviewResult{}, false
	}

	validStudents := make([]imports.StudentRow, 0, len(res.Students))
	for _, st := range res.Students {
		if _, exists := groupMap[strings.ToLower(st.GroupName)]; !exists {
			res.Errors = append(res.Errors, imports.RowError{
				Row:     st.RowNumber,
				Field:   "group_name",
				Message: "группа не найдена: " + st.GroupName,
			})
			continue
		}
		if st.DormitoryName != "" {
			if _, exists := dormMap[strings.ToLower(st.DormitoryName)]; !exists {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     st.RowNumber,
					Field:   "dormitory_name",
					Message: "общежитие не найдено: " + st.DormitoryName,
				})
				continue
			}
		}
		validStudents = append(validStudents, st)
	}
	res.Students = validStudents
	res.ValidRows = len(validStudents)
	return res, true
}

func (s *Server) applyGroupImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	res, facMap, curatorMap, ok := s.parseAndValidateGroups(w, r, claims)
	if !ok {
		return
	}

	created := 0
	skipped := 0
	for _, g := range res.Groups {
		fid, exists := facMap[strings.ToLower(g.FacultyCode)]
		if !exists {
			skipped++
			continue
		}
		var curatorID *uuid.UUID
		if g.CuratorUsername != "" {
			cu, found := curatorMap[strings.ToLower(g.CuratorUsername)]
			if !found {
				skipped++
				continue
			}
			curatorID = &cu.ID
		}
		if _, err := s.structure.CreateStudyGroup(r.Context(), fid, g.Name, g.AdmissionYear, g.Shift, curatorID); err != nil {
			skipped++
			continue
		}
		created++
	}
	s.recordAudit(r, actorID, "created", "group_import", nil, map[string]int{"created": created, "skipped": skipped})
	httpserver.WriteJSON(w, http.StatusOK, gen.ImportApplyResponse{
		CreatedCount: created,
		SkippedCount: skipped,
		Errors:       toImportRowErrors(res.Errors),
	})
}

func (s *Server) parseAndValidateGroups(
	w http.ResponseWriter,
	r *http.Request,
	claims platformauth.Claims,
) (imports.PreviewResult, map[string]uuid.UUID, map[string]users.User, bool) {
	raw, _, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return imports.PreviewResult{}, nil, nil, false
	}
	rows, err := imports.ParseTable(raw)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", err.Error(), "")
		return imports.PreviewResult{}, nil, nil, false
	}
	res := imports.ParseGroupRows(rows)
	facMap, err := s.facultyCodeMap(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения факультетов", "")
		return imports.PreviewResult{}, nil, nil, false
	}
	userList, err := s.users.List(r.Context(), 500)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователей", "")
		return imports.PreviewResult{}, nil, nil, false
	}
	curatorMap := make(map[string]users.User, len(userList))
	for _, u := range userList {
		if u.IsActive {
			curatorMap[strings.ToLower(strings.TrimSpace(u.Username))] = u
		}
	}
	canAssignCurator := platformauth.HasPermission(claims.Role, platformauth.PermCuratorsAssign)

	valid := make([]imports.GroupRow, 0, len(res.Groups))
	for _, g := range res.Groups {
		fid, exists := facMap[strings.ToLower(g.FacultyCode)]
		if !exists {
			res.Errors = append(res.Errors, imports.RowError{
				Row:     g.RowNumber,
				Field:   "faculty_code",
				Message: "факультет не найден или недоступен: " + g.FacultyCode,
			})
			continue
		}
		if g.CuratorUsername != "" {
			if !canAssignCurator {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     g.RowNumber,
					Field:   "curator_username",
					Message: "недостаточно прав для назначения куратора",
				})
				continue
			}
			cu, okCurator := curatorMap[strings.ToLower(g.CuratorUsername)]
			if !okCurator {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     g.RowNumber,
					Field:   "curator_username",
					Message: "куратор не найден среди активных сотрудников: " + g.CuratorUsername,
				})
				continue
			}
			if cu.Role != platformauth.RoleTeacher {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     g.RowNumber,
					Field:   "curator_username",
					Message: "куратором можно назначить только преподавателя",
				})
				continue
			}
			if cu.FacultyID != nil && *cu.FacultyID != fid {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     g.RowNumber,
					Field:   "curator_username",
					Message: "куратор относится к другому факультету",
				})
				continue
			}
		}
		valid = append(valid, g)
	}
	res.Groups = valid
	res.ValidRows = len(valid)
	return res, facMap, curatorMap, true
}

func (s *Server) applyUserImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	res, facMap, ok := s.parseAndValidateUsers(w, r, claims)
	if !ok {
		return
	}

	created := 0
	skipped := 0
	creds := make([]gen.ImportedUserCredential, 0, len(res.Users))
	for _, u := range res.Users {
		var fid *uuid.UUID
		var facCodePtr *string
		if u.FacultyCode != "" {
			if id, found := facMap[strings.ToLower(u.FacultyCode)]; found {
				fid = &id
				fc := u.FacultyCode
				facCodePtr = &fc
			}
		}
		password := u.Password
		if u.AutoPassword || strings.TrimSpace(password) == "" {
			generated, genErr := imports.GenerateTemporaryPassword()
			if genErr != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка генерации временного пароля", "")
				return
			}
			password = generated
		}
		if _, err := s.users.Create(r.Context(), users.CreateInput{
			Username:           u.Username,
			FullName:           u.FullName,
			Role:               platformauth.Role(u.Role),
			FacultyID:          fid,
			Password:           password,
			MustChangePassword: true,
		}); err != nil {
			skipped++
			continue
		}
		created++
		creds = append(creds, gen.ImportedUserCredential{
			Username:          u.Username,
			FullName:          u.FullName,
			Role:              u.Role,
			FacultyCode:       facCodePtr,
			TemporaryPassword: password,
		})
	}
	var createdCreds *[]gen.ImportedUserCredential
	if len(creds) > 0 {
		createdCreds = &creds
	}
	s.recordAudit(r, actorID, "created", "user_import", nil, map[string]int{"created": created, "skipped": skipped})
	httpserver.WriteJSON(w, http.StatusOK, gen.ImportApplyResponse{
		CreatedCount:       created,
		SkippedCount:       skipped,
		Errors:             toImportRowErrors(res.Errors),
		CreatedCredentials: createdCreds,
	})
}

func (s *Server) parseAndValidateUsers(
	w http.ResponseWriter,
	r *http.Request,
	claims platformauth.Claims,
) (imports.PreviewResult, map[string]uuid.UUID, bool) {
	raw, _, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return imports.PreviewResult{}, nil, false
	}
	rows, err := imports.ParseTable(raw)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", err.Error(), "")
		return imports.PreviewResult{}, nil, false
	}
	res := imports.ParseUserRows(rows)
	facMap, err := s.facultyCodeMap(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения факультетов", "")
		return imports.PreviewResult{}, nil, false
	}

	valid := make([]imports.UserRow, 0, len(res.Users))
	for _, u := range res.Users {
		role := platformauth.Role(u.Role)
		if !platformauth.CanManageRole(claims.Role, role) {
			res.Errors = append(res.Errors, imports.RowError{
				Row:     u.RowNumber,
				Field:   "role",
				Message: "недостаточно прав для роли: " + u.Role,
			})
			continue
		}
		needsFac := role == platformauth.RoleDean || role == platformauth.RoleViceDean || role == platformauth.RoleTeacher
		if needsFac {
			if u.FacultyCode == "" {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     u.RowNumber,
					Field:   "faculty_code",
					Message: "для этой роли требуется код факультета",
				})
				continue
			}
			if _, exists := facMap[strings.ToLower(u.FacultyCode)]; !exists {
				res.Errors = append(res.Errors, imports.RowError{
					Row:     u.RowNumber,
					Field:   "faculty_code",
					Message: "факультет не найден: " + u.FacultyCode,
				})
				continue
			}
		} else if u.FacultyCode != "" {
			res.Errors = append(res.Errors, imports.RowError{
				Row:     u.RowNumber,
				Field:   "faculty_code",
				Message: "для руководящих и админ-ролей faculty_code должен быть пустым",
			})
			continue
		}
		valid = append(valid, u)
	}
	res.Users = valid
	res.ValidRows = len(valid)
	return res, facMap, true
}

func (s *Server) facultyCodeMap(r *http.Request, claims platformauth.Claims) (map[string]uuid.UUID, error) {
	faculties, err := s.structure.ListFaculties(r.Context())
	if err != nil {
		return nil, err
	}
	scope := platformauth.ScopeForRole(claims.Role)
	fid := claimsFacultyID(claims)
	out := make(map[string]uuid.UUID, len(faculties))
	for _, f := range faculties {
		if scope == platformauth.ScopeFaculty && (fid == nil || *fid != f.ID) {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(f.Code))] = f.ID
		out[strings.ToLower(strings.TrimSpace(f.Name))] = f.ID
	}
	return out, nil
}

func (s *Server) dormitoryNameMap(r *http.Request) (map[string]uuid.UUID, error) {
	items, err := s.structure.ListDormitories(r.Context())
	if err != nil {
		return nil, err
	}
	out := make(map[string]uuid.UUID, len(items))
	for _, d := range items {
		out[strings.ToLower(strings.TrimSpace(d.Name))] = d.ID
	}
	return out, nil
}

func (s *Server) groupNameMap(r *http.Request, claims platformauth.Claims) (map[string]uuid.UUID, error) {
	scope := platformauth.ScopeForRole(claims.Role)
	var facultyID, curatorID *uuid.UUID
	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			return map[string]uuid.UUID{}, nil
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		uid := claimsUserID(claims)
		curatorID = &uid
	case platformauth.ScopeAll:
	}

	groups, err := s.structure.ListStudyGroupsScoped(r.Context(), facultyID, curatorID, 500)
	if err != nil {
		return nil, err
	}
	out := make(map[string]uuid.UUID, len(groups))
	for _, g := range groups {
		out[strings.ToLower(strings.TrimSpace(g.Name))] = g.ID
	}
	return out, nil
}
