package api

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path"
	"strings"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
	"github.com/OrazDurdyyew/unitrack/backend/internal/users"
)

const (
	maxImportUploadBytes = 64 << 20
	maxImportFiles       = 200
)

type importUploadFile struct {
	Filename string
	RelPath  string
	Data     []byte
}

type decodedImportRequest struct {
	Files       []importUploadFile
	GroupID     *uuid.UUID
	DormitoryID *uuid.UUID
	DefaultRoom string
}

func decodeImportRequest(r *http.Request) (decodedImportRequest, error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(maxImportUploadBytes); err != nil {
			return decodedImportRequest{}, fmt.Errorf("ошибка чтения файла: %w", err)
		}
		var out decodedImportRequest
		if rawGID := strings.TrimSpace(r.FormValue("group_id")); rawGID != "" {
			parsed, err := uuid.Parse(rawGID)
			if err != nil {
				return decodedImportRequest{}, fmt.Errorf("некорректный group_id: %w", err)
			}
			out.GroupID = &parsed
		}
		if rawDID := strings.TrimSpace(r.FormValue("dormitory_id")); rawDID != "" {
			parsed, err := uuid.Parse(rawDID)
			if err != nil {
				return decodedImportRequest{}, fmt.Errorf("некорректный dormitory_id: %w", err)
			}
			out.DormitoryID = &parsed
		}
		out.DefaultRoom = strings.TrimSpace(r.FormValue("default_room"))

		var allHeaders []*importFileHeaderEntry
		fileHeaders := r.MultipartForm.File["file"]
		extraHeaders := r.MultipartForm.File["files"]
		relPaths := r.MultipartForm.Value["file_path"]
		allHeaders = make([]*importFileHeaderEntry, 0, len(fileHeaders)+len(extraHeaders))
		for i, fh := range fileHeaders {
			rel := fh.Filename
			if i < len(relPaths) && strings.TrimSpace(relPaths[i]) != "" {
				rel = relPaths[i]
			}
			allHeaders = append(allHeaders, &importFileHeaderEntry{Filename: fh.Filename, RelPath: rel, Header: fh})
		}
		for i, fh := range extraHeaders {
			idx := len(fileHeaders) + i
			rel := fh.Filename
			if idx < len(relPaths) && strings.TrimSpace(relPaths[idx]) != "" {
				rel = relPaths[idx]
			}
			allHeaders = append(allHeaders, &importFileHeaderEntry{Filename: fh.Filename, RelPath: rel, Header: fh})
		}
		if len(allHeaders) == 0 {
			return decodedImportRequest{}, fmt.Errorf("файл не передан")
		}
		if len(allHeaders) > maxImportFiles {
			return decodedImportRequest{}, fmt.Errorf("слишком много файлов (максимум %d)", maxImportFiles)
		}

		var totalBytes int64
		for _, entry := range allHeaders {
			if imports.IsIgnoredImportFilename(entry.RelPath) || imports.IsIgnoredImportFilename(entry.Filename) {
				continue
			}
			f, err := entry.Header.Open()
			if err != nil {
				return decodedImportRequest{}, fmt.Errorf("ошибка открытия файла %s: %w", entry.Filename, err)
			}
			data, readErr := io.ReadAll(io.LimitReader(f, maxImportUploadBytes+1))
			_ = f.Close()
			if readErr != nil {
				return decodedImportRequest{}, fmt.Errorf("ошибка чтения файла %s: %w", entry.Filename, readErr)
			}
			totalBytes += int64(len(data))
			if totalBytes > maxImportUploadBytes {
				return decodedImportRequest{}, fmt.Errorf("превышен максимальный суммарный размер файлов")
			}
			out.Files = append(out.Files, importUploadFile{
				Filename: entry.Filename,
				RelPath:  entry.RelPath,
				Data:     data,
			})
		}
		if len(out.Files) == 0 {
			return decodedImportRequest{}, fmt.Errorf("не найдено поддерживаемых файлов (.xlsx, .docx, .csv)")
		}
		return out, nil
	}

	var payload gen.ImportPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		return decodedImportRequest{}, err
	}
	var out decodedImportRequest
	if payload.GroupId != nil {
		id := uuid.UUID(*payload.GroupId)
		out.GroupID = &id
	}
	if payload.DormitoryId != nil {
		id := uuid.UUID(*payload.DormitoryId)
		out.DormitoryID = &id
	}
	if payload.DefaultRoom != nil {
		out.DefaultRoom = strings.TrimSpace(*payload.DefaultRoom)
	}
	if payload.XlsxBase64 != nil && *payload.XlsxBase64 != "" {
		data, err := base64.StdEncoding.DecodeString(*payload.XlsxBase64)
		if err != nil {
			return decodedImportRequest{}, err
		}
		out.Files = []importUploadFile{{Filename: "import.xlsx", RelPath: "import.xlsx", Data: data}}
		return out, nil
	}
	if payload.Csv != nil {
		out.Files = []importUploadFile{{Filename: "import.csv", RelPath: "import.csv", Data: []byte(*payload.Csv)}}
		return out, nil
	}
	return decodedImportRequest{}, fmt.Errorf("пустое тело импорта")
}

type importFileHeaderEntry struct {
	Filename string
	RelPath  string
	Header   *multipart.FileHeader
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
		v, ok := s.parseAndValidateStudents(w, r, claims)
		if !ok {
			return
		}
		updateRows := v.UpdateRows
		filesProcessed := v.FilesProcessed
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:           gen.Students,
			TotalRows:      v.Result.TotalRows,
			ValidRows:      v.Result.ValidRows,
			UpdateRows:     &updateRows,
			FilesProcessed: &filesProcessed,
			Errors:         toImportRowErrors(v.Result.Errors),
		})
	case gen.Groups:
		claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
		if !ok {
			return
		}
		res, _, _, filesProcessed, ok := s.parseAndValidateGroups(w, r, claims)
		if !ok {
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:           gen.Groups,
			TotalRows:      res.TotalRows,
			ValidRows:      res.ValidRows,
			FilesProcessed: &filesProcessed,
			Errors:         toImportRowErrors(res.Errors),
		})
	case gen.Users:
		claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
		if !ok {
			return
		}
		res, _, filesProcessed, ok := s.parseAndValidateUsers(w, r, claims)
		if !ok {
			return
		}
		httpserver.WriteJSON(w, http.StatusOK, gen.ImportPreviewResponse{
			Kind:           gen.Users,
			TotalRows:      res.TotalRows,
			ValidRows:      res.ValidRows,
			FilesProcessed: &filesProcessed,
			Errors:         toImportRowErrors(res.Errors),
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

type validatedStudentRow struct {
	Row              imports.StudentRow
	MatchedStudentID *uuid.UUID
}

type validatedStudentsImport struct {
	Result         imports.PreviewResult
	Rows           []validatedStudentRow
	UpdateRows     int
	FilesProcessed int
	GroupMap       map[string]uuid.UUID
	DormMap        map[string]uuid.UUID
}

func (s *Server) applyStudentImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	v, ok := s.parseAndValidateStudents(w, r, claims)
	if !ok {
		return
	}

	created := 0
	updated := 0
	skipped := 0
	for _, item := range v.Rows {
		st := item.Row
		var phone, room *string
		if st.Phone != "" {
			p := st.Phone
			phone = &p
		}
		var dormID *uuid.UUID
		if st.DormitoryName != "" {
			if did, found := v.DormMap[strings.ToLower(st.DormitoryName)]; found {
				dormID = &did
				if st.DormitoryRoom != "" {
					rm := st.DormitoryRoom
					room = &rm
				}
			}
		}

		if item.MatchedStudentID != nil {
			if _, err := s.students.Update(r.Context(), *item.MatchedStudentID, students.UpdateInput{
				DormitoryID:   dormID,
				DormitoryRoom: room,
				Phone:         phone,
			}); err != nil {
				skipped++
				continue
			}
			updated++
			continue
		}

		gid, exists := v.GroupMap[strings.ToLower(st.GroupName)]
		if !exists {
			skipped++
			continue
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
	s.recordAudit(r, actorID, "created", "student_import", nil, map[string]int{
		"created": created,
		"updated": updated,
		"skipped": skipped,
		"files":   v.FilesProcessed,
	})
	httpserver.WriteJSON(w, http.StatusOK, gen.ImportApplyResponse{
		CreatedCount: created,
		UpdatedCount: &updated,
		SkippedCount: skipped,
		Errors:       toImportRowErrors(v.Result.Errors),
	})
}

func normalizeStudentName(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

type studentMatchIndex struct {
	loaded         bool
	byCard         map[string]students.Student
	byNameAndGroup map[string]students.Student
	byName         map[string][]students.Student
}

func (s *Server) loadStudentMatchIndex(r *http.Request, claims platformauth.Claims) (studentMatchIndex, error) {
	allowedMap, allowedIDs, err := s.allowedGroupIDs(r.Context(), claims)
	if err != nil {
		return studentMatchIndex{}, err
	}
	idx := studentMatchIndex{
		loaded:         true,
		byCard:         map[string]students.Student{},
		byNameAndGroup: map[string]students.Student{},
		byName:         map[string][]students.Student{},
	}
	if allowedMap != nil && len(allowedIDs) == 0 {
		return idx, nil
	}
	list, err := s.students.ListAllByScope(r.Context(), nil, allowedIDs, allowedMap != nil)
	if err != nil {
		return studentMatchIndex{}, err
	}
	for _, st := range list {
		if card := strings.ToLower(strings.TrimSpace(st.StudentCardNumber)); card != "" {
			idx.byCard[card] = st
		}
		norm := normalizeStudentName(st.FullName)
		if norm != "" {
			idx.byNameAndGroup[norm+"\x00"+st.GroupID.String()] = st
			idx.byName[norm] = append(idx.byName[norm], st)
		}
	}
	return idx, nil
}

func prefixFileError(multi bool, baseName, msg string) string {
	if !multi {
		return msg
	}
	return fmt.Sprintf("[%s] %s", baseName, msg)
}

func (s *Server) parseAndValidateStudents(w http.ResponseWriter, r *http.Request, claims platformauth.Claims) (validatedStudentsImport, bool) {
	req, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return validatedStudentsImport{}, false
	}

	var defaultGroupName string
	if req.GroupID != nil {
		targetGroup, gErr := s.structure.GetStudyGroup(r.Context(), *req.GroupID)
		if errors.Is(gErr, structure.ErrNotFound) {
			httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Группа не найдена", "")
			return validatedStudentsImport{}, false
		}
		if gErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения целевой группы", "")
			return validatedStudentsImport{}, false
		}
		if !s.canAccessGroup(r.Context(), claims, targetGroup.ID) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанной группе", "")
			return validatedStudentsImport{}, false
		}
		defaultGroupName = targetGroup.Name
	}

	groupMap, groupCanonical, err := s.groupNameMaps(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения групп", "")
		return validatedStudentsImport{}, false
	}
	dormMap, dormCanonical, err := s.dormitoryNameMaps(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения общежитий", "")
		return validatedStudentsImport{}, false
	}

	var explicitDormName string
	if req.DormitoryID != nil {
		dorms, dErr := s.structure.ListDormitories(r.Context())
		if dErr != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения общежитий", "")
			return validatedStudentsImport{}, false
		}
		for _, d := range dorms {
			if d.ID == *req.DormitoryID {
				explicitDormName = d.Name
				break
			}
		}
		if explicitDormName == "" {
			httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Общежитие не найдено", "")
			return validatedStudentsImport{}, false
		}
	}

	var matchIdx studentMatchIndex
	if req.DormitoryID != nil {
		matchIdx, err = s.loadStudentMatchIndex(r, claims)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения студентов для сопоставления", "")
			return validatedStudentsImport{}, false
		}
	}

	multi := len(req.Files) > 1
	combined := imports.PreviewResult{Kind: imports.KindStudents, Errors: []imports.RowError{}}
	validRows := make([]validatedStudentRow, 0)
	updateRows := 0
	filesProcessed := 0

	for _, file := range req.Files {
		baseName := path.Base(strings.ReplaceAll(file.RelPath, "\\", "/"))
		segments := imports.PathSegmentsWithoutExt(file.RelPath)

		fileGroupName := defaultGroupName
		matchedGroupSegIdx := -1
		if fileGroupName == "" {
			for i := len(segments) - 1; i >= 0; i-- {
				if canon, ok := groupCanonical[strings.ToLower(segments[i])]; ok {
					fileGroupName = canon
					matchedGroupSegIdx = i
					break
				}
			}
		}

		fileDormName := explicitDormName
		matchedDormSegIdx := -1
		if fileDormName == "" {
			for i := len(segments) - 1; i >= 0; i-- {
				if i == matchedGroupSegIdx {
					continue
				}
				if canon, ok := dormCanonical[strings.ToLower(segments[i])]; ok {
					fileDormName = canon
					matchedDormSegIdx = i
					break
				}
			}
		}

		fileDefaultRoom := req.DefaultRoom
		if fileDefaultRoom == "" && fileDormName != "" {
			for i := len(segments) - 1; i >= 0; i-- {
				if i == matchedGroupSegIdx || i == matchedDormSegIdx {
					continue
				}
				if rm := imports.ExtractRoomFromText(segments[i]); rm != "" {
					fileDefaultRoom = rm
					break
				}
			}
		}

		rows, pErr := imports.ParseTable(file.Data)
		if pErr != nil {
			if !multi {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", pErr.Error(), "")
				return validatedStudentsImport{}, false
			}
			combined.Errors = append(combined.Errors, imports.RowError{
				Row:     1,
				Field:   "file",
				Message: prefixFileError(true, baseName, pErr.Error()),
			})
			continue
		}
		filesProcessed++

		fileStem := ""
		if len(segments) > 0 {
			fileStem = segments[len(segments)-1]
		}
		fileRes := imports.ParseStudentRowsWithOptions(rows, imports.StudentParseOptions{
			DefaultGroupName:     fileGroupName,
			DefaultDormitoryName: fileDormName,
			DefaultRoom:          fileDefaultRoom,
			AllowDormitoryMatch:  fileDormName != "",
			SourceFilename:       fileStem,
			KnownGroups:          groupCanonical,
			KnownDormitories:     dormCanonical,
		})
		combined.TotalRows += fileRes.TotalRows
		for _, re := range fileRes.Errors {
			re.Message = prefixFileError(multi, baseName, re.Message)
			combined.Errors = append(combined.Errors, re)
		}

		for _, st := range fileRes.Students {
			if st.DormitoryName != "" {
				if _, exists := dormMap[strings.ToLower(st.DormitoryName)]; !exists {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     st.RowNumber,
						Field:   "dormitory_name",
						Message: prefixFileError(multi, baseName, "общежитие не найдено: "+st.DormitoryName),
					})
					continue
				}
			}

			dormTargeted := req.DormitoryID != nil || st.DormitoryName != ""
			if dormTargeted && !matchIdx.loaded {
				matchIdx, err = s.loadStudentMatchIndex(r, claims)
				if err != nil {
					httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения студентов для сопоставления", "")
					return validatedStudentsImport{}, false
				}
			}

			if dormTargeted {
				var matched *students.Student
				if !st.AutoCard && st.StudentCardNumber != "" {
					if found, okCard := matchIdx.byCard[strings.ToLower(strings.TrimSpace(st.StudentCardNumber))]; okCard {
						copySt := found
						matched = &copySt
					}
				}
				if matched == nil && st.GroupName != "" {
					if gid, okGrp := groupMap[strings.ToLower(st.GroupName)]; okGrp {
						if found, okNG := matchIdx.byNameAndGroup[normalizeStudentName(st.FullName)+"\x00"+gid.String()]; okNG {
							copySt := found
							matched = &copySt
						}
					}
				}
				if matched == nil && st.GroupName == "" {
					matches := matchIdx.byName[normalizeStudentName(st.FullName)]
					if len(matches) == 1 {
						copySt := matches[0]
						matched = &copySt
					} else if len(matches) > 1 {
						combined.Errors = append(combined.Errors, imports.RowError{
							Row:     st.RowNumber,
							Field:   "full_name",
							Message: prefixFileError(multi, baseName, "найдено несколько студентов с таким ФИО — укажите группу или номер студенческого"),
						})
						continue
					}
				}

				if matched != nil {
					validRows = append(validRows, validatedStudentRow{
						Row:              st,
						MatchedStudentID: &matched.ID,
					})
					updateRows++
					continue
				}
			}

			if st.GroupName == "" {
				combined.Errors = append(combined.Errors, imports.RowError{
					Row:     st.RowNumber,
					Field:   "group_name",
					Message: prefixFileError(multi, baseName, "студент не найден в базе; укажите группу для создания нового"),
				})
				continue
			}
			if _, exists := groupMap[strings.ToLower(st.GroupName)]; !exists {
				combined.Errors = append(combined.Errors, imports.RowError{
					Row:     st.RowNumber,
					Field:   "group_name",
					Message: prefixFileError(multi, baseName, "группа не найдена: "+st.GroupName),
				})
				continue
			}
			validRows = append(validRows, validatedStudentRow{Row: st})
		}
	}

	combined.ValidRows = len(validRows)
	return validatedStudentsImport{
		Result:         combined,
		Rows:           validRows,
		UpdateRows:     updateRows,
		FilesProcessed: filesProcessed,
		GroupMap:       groupMap,
		DormMap:        dormMap,
	}, true
}

func (s *Server) applyGroupImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	res, facMap, curatorMap, filesProcessed, ok := s.parseAndValidateGroups(w, r, claims)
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
	s.recordAudit(r, actorID, "created", "group_import", nil, map[string]int{"created": created, "skipped": skipped, "files": filesProcessed})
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
) (imports.PreviewResult, map[string]uuid.UUID, map[string]users.User, int, bool) {
	req, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return imports.PreviewResult{}, nil, nil, 0, false
	}
	facMap, err := s.facultyCodeMap(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения факультетов", "")
		return imports.PreviewResult{}, nil, nil, 0, false
	}
	userList, err := s.users.List(r.Context(), 500)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения пользователей", "")
		return imports.PreviewResult{}, nil, nil, 0, false
	}
	curatorMap := make(map[string]users.User, len(userList))
	for _, u := range userList {
		if u.IsActive {
			curatorMap[strings.ToLower(strings.TrimSpace(u.Username))] = u
		}
	}
	canAssignCurator := platformauth.HasPermission(claims.Role, platformauth.PermCuratorsAssign)

	multi := len(req.Files) > 1
	combined := imports.PreviewResult{Kind: imports.KindGroups, Errors: []imports.RowError{}}
	valid := make([]imports.GroupRow, 0)
	filesProcessed := 0

	for _, file := range req.Files {
		baseName := path.Base(strings.ReplaceAll(file.RelPath, "\\", "/"))
		rows, pErr := imports.ParseTable(file.Data)
		if pErr != nil {
			if !multi {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", pErr.Error(), "")
				return imports.PreviewResult{}, nil, nil, 0, false
			}
			combined.Errors = append(combined.Errors, imports.RowError{
				Row:     1,
				Field:   "file",
				Message: prefixFileError(true, baseName, pErr.Error()),
			})
			continue
		}
		filesProcessed++
		res := imports.ParseGroupRows(rows)
		combined.TotalRows += res.TotalRows
		for _, re := range res.Errors {
			re.Message = prefixFileError(multi, baseName, re.Message)
			combined.Errors = append(combined.Errors, re)
		}
		for _, g := range res.Groups {
			if _, exists := facMap[strings.ToLower(g.FacultyCode)]; !exists {
				combined.Errors = append(combined.Errors, imports.RowError{
					Row:     g.RowNumber,
					Field:   "faculty_code",
					Message: prefixFileError(multi, baseName, "факультет не найден или недоступен: "+g.FacultyCode),
				})
				continue
			}
			if g.CuratorUsername != "" {
				if !canAssignCurator {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     g.RowNumber,
						Field:   "curator_username",
						Message: prefixFileError(multi, baseName, "недостаточно прав для назначения куратора"),
					})
					continue
				}
				cu, okCurator := curatorMap[strings.ToLower(g.CuratorUsername)]
				if !okCurator {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     g.RowNumber,
						Field:   "curator_username",
						Message: prefixFileError(multi, baseName, "куратор не найден среди активных сотрудников: "+g.CuratorUsername),
					})
					continue
				}
				if cu.Role != platformauth.RoleTeacher {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     g.RowNumber,
						Field:   "curator_username",
						Message: prefixFileError(multi, baseName, "куратором можно назначить только преподавателя"),
					})
					continue
				}
				fid := facMap[strings.ToLower(g.FacultyCode)]
				if cu.FacultyID != nil && *cu.FacultyID != fid {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     g.RowNumber,
						Field:   "curator_username",
						Message: prefixFileError(multi, baseName, "куратор относится к другому факультету"),
					})
					continue
				}
			}
			valid = append(valid, g)
		}
	}
	combined.Groups = valid
	combined.ValidRows = len(valid)
	return combined, facMap, curatorMap, filesProcessed, true
}

func (s *Server) applyUserImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermUsersWrite)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	res, facMap, filesProcessed, ok := s.parseAndValidateUsers(w, r, claims)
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
	s.recordAudit(r, actorID, "created", "user_import", nil, map[string]int{"created": created, "skipped": skipped, "files": filesProcessed})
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
) (imports.PreviewResult, map[string]uuid.UUID, int, bool) {
	req, err := decodeImportRequest(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный файл импорта", err.Error())
		return imports.PreviewResult{}, nil, 0, false
	}
	facMap, err := s.facultyCodeMap(r, claims)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения факультетов", "")
		return imports.PreviewResult{}, nil, 0, false
	}

	multi := len(req.Files) > 1
	combined := imports.PreviewResult{Kind: imports.KindUsers, Errors: []imports.RowError{}}
	valid := make([]imports.UserRow, 0)
	filesProcessed := 0

	for _, file := range req.Files {
		baseName := path.Base(strings.ReplaceAll(file.RelPath, "\\", "/"))
		rows, pErr := imports.ParseTable(file.Data)
		if pErr != nil {
			if !multi {
				httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_table", pErr.Error(), "")
				return imports.PreviewResult{}, nil, 0, false
			}
			combined.Errors = append(combined.Errors, imports.RowError{
				Row:     1,
				Field:   "file",
				Message: prefixFileError(true, baseName, pErr.Error()),
			})
			continue
		}
		filesProcessed++
		res := imports.ParseUserRows(rows)
		combined.TotalRows += res.TotalRows
		for _, re := range res.Errors {
			re.Message = prefixFileError(multi, baseName, re.Message)
			combined.Errors = append(combined.Errors, re)
		}

		for _, u := range res.Users {
			role := platformauth.Role(u.Role)
			if !platformauth.CanManageRole(claims.Role, role) {
				combined.Errors = append(combined.Errors, imports.RowError{
					Row:     u.RowNumber,
					Field:   "role",
					Message: prefixFileError(multi, baseName, "недостаточно прав для роли: "+u.Role),
				})
				continue
			}
			needsFac := role == platformauth.RoleDean || role == platformauth.RoleViceDean || role == platformauth.RoleTeacher
			if needsFac {
				if u.FacultyCode == "" {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     u.RowNumber,
						Field:   "faculty_code",
						Message: prefixFileError(multi, baseName, "для этой роли требуется код факультета"),
					})
					continue
				}
				if _, exists := facMap[strings.ToLower(u.FacultyCode)]; !exists {
					combined.Errors = append(combined.Errors, imports.RowError{
						Row:     u.RowNumber,
						Field:   "faculty_code",
						Message: prefixFileError(multi, baseName, "факультет не найден: "+u.FacultyCode),
					})
					continue
				}
			} else if u.FacultyCode != "" {
				combined.Errors = append(combined.Errors, imports.RowError{
					Row:     u.RowNumber,
					Field:   "faculty_code",
					Message: prefixFileError(multi, baseName, "для руководящих и админ-ролей faculty_code должен быть пустым"),
				})
				continue
			}
			valid = append(valid, u)
		}
	}
	combined.Users = valid
	combined.ValidRows = len(valid)
	return combined, facMap, filesProcessed, true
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

func (s *Server) dormitoryNameMaps(r *http.Request) (map[string]uuid.UUID, map[string]string, error) {
	items, err := s.structure.ListDormitories(r.Context())
	if err != nil {
		return nil, nil, err
	}
	out := make(map[string]uuid.UUID, len(items))
	canon := make(map[string]string, len(items))
	for _, d := range items {
		key := strings.ToLower(strings.TrimSpace(d.Name))
		out[key] = d.ID
		canon[key] = d.Name
	}
	return out, canon, nil
}

func (s *Server) groupNameMaps(r *http.Request, claims platformauth.Claims) (map[string]uuid.UUID, map[string]string, error) {
	scope := platformauth.ScopeForRole(claims.Role)
	var facultyID, curatorID *uuid.UUID
	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			return map[string]uuid.UUID{}, map[string]string{}, nil
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		uid := claimsUserID(claims)
		curatorID = &uid
	case platformauth.ScopeAll:
	}

	groups, err := s.structure.ListStudyGroupsScoped(r.Context(), facultyID, curatorID, 500)
	if err != nil {
		return nil, nil, err
	}
	out := make(map[string]uuid.UUID, len(groups))
	canon := make(map[string]string, len(groups))
	for _, g := range groups {
		key := strings.ToLower(strings.TrimSpace(g.Name))
		out[key] = g.ID
		canon[key] = g.Name
	}
	return out, canon, nil
}
