package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reasons"
	"github.com/OrazDurdyyew/unitrack/backend/internal/structure"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func (s *Server) CreateStudyGroup(w http.ResponseWriter, r *http.Request, _ gen.CreateStudyGroupParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.CreateStudyGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	g, err := s.structure.CreateStudyGroup(r.Context(), body.FacultyId, body.Name, body.AdmissionYear, string(body.Shift), body.CuratorId)
	if errors.Is(err, structure.ErrConflict) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "conflict", "Группа с таким названием уже существует", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания группы", "")
		return
	}
	_ = s.audit.Record(r.Context(), actorID, "created", "study_group", &g.ID, nil, map[string]string{"name": g.Name})
	httpserver.WriteJSON(w, http.StatusCreated, mapStudyGroup(g))
}

func (s *Server) UpdateStudyGroup(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateStudyGroupParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermGroupsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateStudyGroupRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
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
	g, err := s.structure.UpdateStudyGroup(r.Context(), id, body.Name, shiftStr, statusStr, body.CuratorId)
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
	_ = s.audit.Record(r.Context(), actorID, "updated", "study_group", &g.ID, nil, map[string]string{"name": g.Name, "status": g.Status})
	httpserver.WriteJSON(w, http.StatusOK, mapStudyGroup(g))
}

func (s *Server) UpdateStudent(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateStudentParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermStudentsWrite)
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateStudentRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	var statusStr *string
	if body.Status != nil {
		v := string(*body.Status)
		statusStr = &v
	}
	st, err := s.students.Update(r.Context(), id, students.UpdateInput{
		FullName:          body.FullName,
		StudentCardNumber: body.StudentCardNumber,
		GroupID:           body.GroupId,
		IsGroupLeader:     body.IsGroupLeader,
		Phone:             body.Phone,
		Status:            statusStr,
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
	_ = s.audit.Record(r.Context(), actorID, "updated", "student", &st.ID, nil, map[string]string{"full_name": st.FullName, "status": st.Status})
	httpserver.WriteJSON(w, http.StatusOK, mapStudent(st))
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

func (s *Server) ListRiskStudents(w http.ResponseWriter, r *http.Request, params gen.ListRiskStudentsParams) {
	if _, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead); !ok {
		return
	}
	minAbs := 3
	if params.MinAbsences != nil && *params.MinAbsences > 0 {
		minAbs = *params.MinAbsences
	}
	rows, err := s.analytics.RiskStudents(r.Context(), params.DateFrom.Time, params.DateTo.Time, minAbs)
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
	startsAt := body.StartsAt.Time
	endsAt := body.EndsAt.Time
	if startsAt.IsZero() {
		startsAt = time.Now().UTC()
	}
	if endsAt.IsZero() {
		endsAt = startsAt.AddDate(1, 0, 0)
	}
	isCur := body.IsCurrent != nil && *body.IsCurrent
	y, err := s.structure.CreateAcademicYear(r.Context(), body.Name, body.StartYear, startsAt, endsAt, isCur)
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
	return gen.StudyGroup{
		Id:            g.ID,
		FacultyId:     g.FacultyID,
		Name:          g.Name,
		AdmissionYear: g.AdmissionYear,
		Course:        g.Course,
		Shift:         gen.StudyShift(g.Shift),
		CuratorId:     g.CuratorID,
		Status:        gen.StudyGroupStatus(g.Status),
	}
}
