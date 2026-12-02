package api

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

// RegisterExtraRoutes регистрирует дополнительные маршруты: импорт и админ-конфигурацию (ADR 0015).
func (s *Server) RegisterExtraRoutes(r chi.Router) {
	r.Post(httpserver.BasePath+"/imports/students/preview", s.PreviewStudentImport)
	r.Post(httpserver.BasePath+"/imports/students/apply", s.ApplyStudentImport)
	s.registerAdminConfigRoutes(r)
}

type csvImportPayload struct {
	CSV string `json:"csv"`
}

func (s *Server) PreviewStudentImport(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite); !ok {
		return
	}
	var payload csvImportPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	res, err := imports.CSVSource{}.ParseStudents(r.Context(), strings.NewReader(payload.CSV))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_csv", err.Error(), "")
		return
	}
	groupMap, err := s.groupNameMap(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения групп", "")
		return
	}
	validCount := 0
	for _, st := range res.Students {
		if _, exists := groupMap[strings.ToLower(st.GroupName)]; !exists {
			res.Errors = append(res.Errors, imports.RowError{
				Row:     st.RowNumber,
				Field:   "group_name",
				Message: "группа не найдена: " + st.GroupName,
			})
			continue
		}
		validCount++
	}
	res.ValidRows = validCount
	httpserver.WriteJSON(w, http.StatusOK, res)
}

func (s *Server) ApplyStudentImport(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var payload csvImportPayload
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	res, err := imports.CSVSource{}.ParseStudents(r.Context(), strings.NewReader(payload.CSV))
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_csv", err.Error(), "")
		return
	}
	groupMap, err := s.groupNameMap(r)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения групп", "")
		return
	}

	created := 0
	skipped := 0
	for _, st := range res.Students {
		gid, exists := groupMap[strings.ToLower(st.GroupName)]
		if !exists {
			skipped++
			continue
		}
		var phone *string
		if st.Phone != "" {
			p := st.Phone
			phone = &p
		}
		_, err := s.students.Create(r.Context(), students.CreateInput{
			FullName:          st.FullName,
			StudentCardNumber: st.StudentCardNumber,
			GroupID:           gid,
			Phone:             phone,
		})
		if err != nil {
			skipped++
			continue
		}
		created++
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "student_import", nil, nil, map[string]int{"created": created, "skipped": skipped})
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{
		"created_count": created,
		"skipped_count": skipped,
		"errors":        res.Errors,
	})
}

func (s *Server) groupNameMap(r *http.Request) (map[string]uuid.UUID, error) {
	groups, err := s.structure.ListStudyGroups(r.Context(), nil, 500)
	if err != nil {
		return nil, err
	}
	out := make(map[string]uuid.UUID, len(groups))
	for _, g := range groups {
		out[strings.ToLower(strings.TrimSpace(g.Name))] = g.ID
	}
	return out, nil
}
