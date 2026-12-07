package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/analytics"
	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/imports"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/settings"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func (s *Server) resolveAnalyticsScope(
	w http.ResponseWriter,
	r *http.Request,
	claims platformauth.Claims,
	requestedFacultyID *openapi_types.UUID,
) (facultyID *uuid.UUID, groupIDs []uuid.UUID, empty, ok bool) {
	facultyID = requestedFacultyID
	switch platformauth.ScopeForRole(claims.Role) {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			return nil, nil, true, true
		}
		if facultyID != nil && *facultyID != *fid {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к сводке другого факультета", "")
			return nil, nil, false, false
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		_, ids, err := s.allowedGroupIDs(r.Context(), claims)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
			return nil, nil, false, false
		}
		if len(ids) == 0 {
			return nil, nil, true, true
		}
		fid := claimsFacultyID(claims)
		if facultyID != nil && (fid == nil || *facultyID != *fid) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к сводке другого факультета", "")
			return nil, nil, false, false
		}
		facultyID = fid
		groupIDs = ids
	case platformauth.ScopeAll:
	}
	return facultyID, groupIDs, false, true
}

func (s *Server) institutionTodayUTC(ctx context.Context) time.Time {
	loc := settings.LoadLocationOrDefault("")
	if s.settings != nil {
		if inst, err := s.settings.GetInstitution(ctx); err == nil {
			loc = settings.LoadLocationOrDefault(inst.Timezone)
		}
	}
	nowLocal := time.Now().In(loc)
	return time.Date(nowLocal.Year(), nowLocal.Month(), nowLocal.Day(), 0, 0, 0, 0, time.UTC)
}

func toDateRange(dateFrom, dateTo *openapi_types.Date, fallbackToday time.Time) (time.Time, time.Time) {
	to := fallbackToday
	if dateTo != nil {
		to = time.Date(dateTo.Year(), dateTo.Month(), dateTo.Day(), 0, 0, 0, 0, time.UTC)
	}
	from := to.AddDate(0, 0, -29)
	if dateFrom != nil {
		from = time.Date(dateFrom.Year(), dateFrom.Month(), dateFrom.Day(), 0, 0, 0, 0, time.UTC)
	}
	return from, to
}

func (s *Server) GetAnalyticsDynamics(w http.ResponseWriter, r *http.Request, params gen.GetAnalyticsDynamicsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	facultyID, groupIDs, empty, ok := s.resolveAnalyticsScope(w, r, claims, params.FacultyId)
	if !ok {
		return
	}
	if empty {
		httpserver.WriteJSON(w, http.StatusOK, gen.DynamicsResponse{Items: []gen.DynamicsPoint{}})
		return
	}
	from, to := toDateRange(params.DateFrom, params.DateTo, s.institutionTodayUTC(r.Context()))
	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	items, err := s.analytics.DynamicsWithOptions(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка расчёта динамики", "")
		return
	}
	out := make([]gen.DynamicsPoint, 0, len(items))
	for _, p := range items {
		out = append(out, gen.DynamicsPoint{
			Date:              toOpenAPIDate(p.Date),
			TotalStudents:     p.TotalStudents,
			PresentCount:      p.PresentCount,
			AbsentCount:       p.AbsentCount,
			LateCount:         p.LateCount,
			AttendancePercent: float32(p.AttendancePercent),
			ReportsCount:      p.ReportsCount,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.DynamicsResponse{Items: out})
}

func (s *Server) GetAnalyticsReasons(w http.ResponseWriter, r *http.Request, params gen.GetAnalyticsReasonsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	facultyID, groupIDs, empty, ok := s.resolveAnalyticsScope(w, r, claims, params.FacultyId)
	if !ok {
		return
	}
	if empty {
		httpserver.WriteJSON(w, http.StatusOK, gen.ReasonsSummaryResponse{
			Items:         []gen.ReasonStatItem{},
			OtherComments: []gen.OtherCommentItem{},
		})
		return
	}
	from, to := toDateRange(params.DateFrom, params.DateTo, s.institutionTodayUTC(r.Context()))
	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	res, err := s.analytics.ReasonsBreakdownWithOptions(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка анализа причин", "")
		return
	}
	items := make([]gen.ReasonStatItem, 0, len(res.Items))
	for _, it := range res.Items {
		items = append(items, gen.ReasonStatItem{
			ReasonId:        it.ReasonID,
			Code:            it.Code,
			Name:            it.Name,
			Count:           it.Count,
			DocumentedCount: it.DocumentedCount,
			Percent:         float32(it.Percent),
		})
	}
	comments := make([]gen.OtherCommentItem, 0, len(res.OtherComments))
	for _, c := range res.OtherComments {
		comments = append(comments, gen.OtherCommentItem{
			ReportDate:  toOpenAPIDate(c.ReportDate),
			StudentName: c.StudentName,
			GroupName:   c.GroupName,
			ReasonName:  c.ReasonName,
			Comment:     c.Comment,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.ReasonsSummaryResponse{
		TotalAbsences: res.TotalAbsences,
		Items:         items,
		OtherComments: comments,
	})
}

func (s *Server) GetAnalyticsDiscipline(w http.ResponseWriter, r *http.Request, params gen.GetAnalyticsDisciplineParams) {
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
		httpserver.WriteJSON(w, http.StatusOK, gen.DisciplineSummaryResponse{
			Date:          toOpenAPIDate(date),
			IsWorkingDay:  date.Weekday() != time.Sunday,
			DayType:       "working",
			ReturnedCount: 0,
			Items:         []gen.DisciplineItem{},
			Returns:       []gen.DisciplineReturnEntry{},
		})
		return
	}
	sum, err := s.analytics.Discipline(r.Context(), date, facultyID, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка отчёта дисциплины", "")
		return
	}
	items := make([]gen.DisciplineItem, 0, len(sum.Items))
	for _, it := range sum.Items {
		items = append(items, gen.DisciplineItem{
			GroupId:        it.GroupID,
			GroupName:      it.GroupName,
			FacultyName:    it.FacultyName,
			ReportTypeId:   it.ReportTypeID,
			ReportTypeName: it.ReportTypeName,
			DueTime:        it.DueTime,
			Status:         gen.DisciplineStatus(it.Status),
			ReportId:       it.ReportID,
			SubmittedAt:    it.SubmittedAt,
			IsLate:         it.IsLate,
			ReturnsCount:   it.ReturnsCount,
		})
	}
	returns := make([]gen.DisciplineReturnEntry, 0, len(sum.Returns))
	for _, ret := range sum.Returns {
		returns = append(returns, gen.DisciplineReturnEntry{
			ReportId:       ret.ReportID,
			GroupName:      ret.GroupName,
			FacultyName:    ret.FacultyName,
			ReportTypeName: ret.ReportTypeName,
			ActorName:      ret.ActorName,
			Comment:        ret.Comment,
			CreatedAt:      ret.CreatedAt,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.DisciplineSummaryResponse{
		Date:          toOpenAPIDate(sum.Date),
		IsWorkingDay:  sum.IsWorkingDay,
		DayType:       sum.DayType,
		DayTitle:      sum.DayTitle,
		ExpectedCount: sum.ExpectedCount,
		OnTimeCount:   sum.OnTimeCount,
		LateCount:     sum.LateCount,
		MissingCount:  sum.MissingCount,
		ReturnedCount: sum.ReturnedCount,
		Items:         items,
		Returns:       returns,
	})
}

func (s *Server) ListAbsentToday(w http.ResponseWriter, r *http.Request, params gen.ListAbsentTodayParams) {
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
	var targetGroupID *uuid.UUID
	if params.GroupId != nil {
		gid := uuid.UUID(*params.GroupId)
		if !s.canAccessGroup(r.Context(), claims, gid) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанной группе", "")
			return
		}
		targetGroupID = &gid
	}
	if empty {
		httpserver.WriteJSON(w, http.StatusOK, gen.AbsentTodayResponse{
			Date:  toOpenAPIDate(date),
			Items: []gen.AbsentStudentTodayItem{},
		})
		return
	}
	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	list, err := s.analytics.AbsentToday(r.Context(), date, facultyID, targetGroupID, includeDrafts, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка списка отсутствующих", "")
		return
	}
	items := make([]gen.AbsentStudentTodayItem, 0, len(list))
	for _, it := range list {
		items = append(items, gen.AbsentStudentTodayItem{
			StudentId:        it.StudentID,
			FullName:         it.FullName,
			GroupId:          it.GroupID,
			GroupName:        it.GroupName,
			FacultyId:        it.FacultyID,
			FacultyName:      it.FacultyName,
			ReportTypeName:   it.ReportTypeName,
			ReasonName:       it.ReasonName,
			CountsAsAbsence:  it.CountsAsAbsence,
			DocumentProvided: it.DocumentProvided,
			Comment:          it.Comment,
			ReportId:         it.ReportID,
			ReportStatus:     it.ReportStatus,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.AbsentTodayResponse{
		Date:  toOpenAPIDate(date),
		Items: items,
	})
}

func (s *Server) GetAnalyticsComparison(w http.ResponseWriter, r *http.Request, params gen.GetAnalyticsComparisonParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	facultyID, groupIDs, empty, ok := s.resolveAnalyticsScope(w, r, claims, params.FacultyId)
	if !ok {
		return
	}
	if empty {
		httpserver.WriteJSON(w, http.StatusOK, gen.ComparisonResponse{
			ByFaculty: []gen.ComparisonRow{},
			ByGroup:   []gen.ComparisonRow{},
		})
		return
	}
	from, to := toDateRange(params.DateFrom, params.DateTo, s.institutionTodayUTC(r.Context()))
	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	sum, err := s.analytics.Comparison(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка сравнения посещаемости", "")
		return
	}
	mapRows := func(in []analytics.ComparisonRow) []gen.ComparisonRow {
		out := make([]gen.ComparisonRow, 0, len(in))
		for _, row := range in {
			out = append(out, gen.ComparisonRow{
				Id:                row.ID,
				Name:              row.Name,
				FacultyId:         row.FacultyID,
				FacultyName:       row.FacultyName,
				ReportsCount:      row.ReportsCount,
				TotalStudents:     row.TotalStudents,
				PresentCount:      row.PresentCount,
				AbsentCount:       row.AbsentCount,
				LateCount:         row.LateCount,
				AttendancePercent: float32(row.AttendancePercent),
			})
		}
		return out
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.ComparisonResponse{
		ByFaculty: mapRows(sum.ByFaculty),
		ByGroup:   mapRows(sum.ByGroup),
	})
}

func (s *Server) ExportAnalyticsXlsx(w http.ResponseWriter, r *http.Request, params gen.ExportAnalyticsXlsxParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermAnalyticsRead)
	if !ok {
		return
	}
	facultyID, groupIDs, empty, ok := s.resolveAnalyticsScope(w, r, claims, params.FacultyId)
	if !ok {
		return
	}
	from, to := toDateRange(params.DateFrom, params.DateTo, s.institutionTodayUTC(r.Context()))
	includeDrafts := params.IncludeDrafts != nil && *params.IncludeDrafts
	kind := gen.Dynamics
	if params.Kind != nil {
		kind = *params.Kind
	}

	var rows [][]string
	sheet := "Analytics"
	filename := "unitrack-analytics.xlsx"

	switch kind {
	case gen.Today:
		sheet = "Today"
		filename = fmt.Sprintf("unitrack-today-%s.xlsx", to.Format("2006-01-02"))
		rows = append(rows, []string{"Faculty", "TotalStudents", "Present", "Absent", "Late", "AttendancePercent", "ReportsSubmitted", "ReportsApproved", "ReportsExpected"})
		if !empty {
			summary, err := s.analytics.TodayWithOptions(r.Context(), to, facultyID, includeDrafts, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			for _, f := range summary.ByFaculty {
				rows = append(rows, []string{
					f.FacultyName,
					strconv.Itoa(f.TotalStudents),
					strconv.Itoa(f.PresentCount),
					strconv.Itoa(f.AbsentCount),
					strconv.Itoa(f.LateCount),
					fmt.Sprintf("%.1f%%", f.AttendancePercent),
					strconv.Itoa(f.ReportsSubmitted),
					strconv.Itoa(f.ReportsApproved),
					strconv.Itoa(f.ReportsExpected),
				})
			}
		}
	case gen.AbsentToday:
		sheet = "AbsentToday"
		filename = fmt.Sprintf("unitrack-absent-%s.xlsx", to.Format("2006-01-02"))
		rows = append(rows, []string{"Student", "Group", "Faculty", "ReportType", "Reason", "CountsAsAbsence", "DocumentProvided", "Comment", "ReportStatus"})
		if !empty {
			list, err := s.analytics.AbsentToday(r.Context(), to, facultyID, nil, includeDrafts, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			for _, item := range list {
				reason := ""
				if item.ReasonName != nil {
					reason = *item.ReasonName
				}
				comment := ""
				if item.Comment != nil {
					comment = *item.Comment
				}
				rows = append(rows, []string{
					item.FullName,
					item.GroupName,
					item.FacultyName,
					item.ReportTypeName,
					reason,
					strconv.FormatBool(item.CountsAsAbsence),
					strconv.FormatBool(item.DocumentProvided),
					comment,
					item.ReportStatus,
				})
			}
		}
	case gen.Comparison:
		sheet = "Comparison"
		filename = fmt.Sprintf("unitrack-comparison-%s-%s.xlsx", from.Format("2006-01-02"), to.Format("2006-01-02"))
		rows = append(rows, []string{"Scope", "Name", "Faculty", "Reports", "TotalStudents", "Present", "Absent", "Late", "AttendancePercent"})
		if !empty {
			comp, err := s.analytics.Comparison(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			for _, rFac := range comp.ByFaculty {
				rows = append(rows, []string{
					"faculty",
					rFac.Name,
					rFac.Name,
					strconv.Itoa(rFac.ReportsCount),
					strconv.Itoa(rFac.TotalStudents),
					strconv.Itoa(rFac.PresentCount),
					strconv.Itoa(rFac.AbsentCount),
					strconv.Itoa(rFac.LateCount),
					fmt.Sprintf("%.1f%%", rFac.AttendancePercent),
				})
			}
			for _, rGrp := range comp.ByGroup {
				facName := ""
				if rGrp.FacultyName != nil {
					facName = *rGrp.FacultyName
				}
				rows = append(rows, []string{
					"group",
					rGrp.Name,
					facName,
					strconv.Itoa(rGrp.ReportsCount),
					strconv.Itoa(rGrp.TotalStudents),
					strconv.Itoa(rGrp.PresentCount),
					strconv.Itoa(rGrp.AbsentCount),
					strconv.Itoa(rGrp.LateCount),
					fmt.Sprintf("%.1f%%", rGrp.AttendancePercent),
				})
			}
		}
	case gen.Risk:
		sheet = "RiskStudents"
		filename = fmt.Sprintf("unitrack-risk-%s-%s.xlsx", from.Format("2006-01-02"), to.Format("2006-01-02"))
		rows = append(rows, []string{"Student", "Group", "TotalAbsences", "UndocumentedAbsences"})
		if !empty {
			threshold := 5
			if s.settings != nil {
				if inst, err := s.settings.GetInstitution(r.Context()); err == nil && inst.RiskAbsencesThreshold > 0 {
					threshold = inst.RiskAbsencesThreshold
				}
			}
			list, err := s.analytics.RiskStudents(r.Context(), from, to, threshold, facultyID, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			for _, st := range list {
				rows = append(rows, []string{
					st.FullName,
					st.GroupName,
					strconv.Itoa(st.AbsencesTotal),
					strconv.Itoa(st.AbsencesUndocumented),
				})
			}
		}
	case gen.Dynamics:
		sheet = "Dynamics"
		filename = fmt.Sprintf("unitrack-dynamics-%s-%s.xlsx", from.Format("2006-01-02"), to.Format("2006-01-02"))
		rows = append(rows, []string{"Date", "Reports", "TotalStudents", "Present", "Absent", "Late", "AttendancePercent"})
		if !empty {
			dyn, err := s.analytics.DynamicsWithOptions(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			reasonsSum, err := s.analytics.ReasonsBreakdownWithOptions(r.Context(), from, to, facultyID, includeDrafts, groupIDs...)
			if err != nil {
				httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка формирования Excel", "")
				return
			}
			for _, p := range dyn {
				rows = append(rows, []string{
					p.Date.Format("2006-01-02"),
					strconv.Itoa(p.ReportsCount),
					strconv.Itoa(p.TotalStudents),
					strconv.Itoa(p.PresentCount),
					strconv.Itoa(p.AbsentCount),
					strconv.Itoa(p.LateCount),
					fmt.Sprintf("%.1f%%", p.AttendancePercent),
				})
			}
			if len(reasonsSum.Items) > 0 {
				rows = append(rows, []string{}, []string{"Reason", "Code", "Count", "Documented", "Percent"})
				for _, rs := range reasonsSum.Items {
					rows = append(rows, []string{
						rs.Name,
						rs.Code,
						strconv.Itoa(rs.Count),
						strconv.Itoa(rs.DocumentedCount),
						fmt.Sprintf("%.1f%%", rs.Percent),
					})
				}
			}
		}
	}

	data, err := imports.WriteXLSX(sheet, rows)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка генерации Excel", "")
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) ListStudentAttendance(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, params gen.ListStudentAttendanceParams) {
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
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к карточке студента", "")
		return
	}
	limit := 100
	if params.Limit != nil {
		limit = *params.Limit
	}
	items, err := s.analytics.StudentAttendanceHistory(r.Context(), id, limit)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения истории посещаемости", "")
		return
	}
	s.recordAudit(r, claimsUserID(claims), "viewed", "student_attendance", &st.ID, nil)
	out := make([]gen.StudentAttendanceEntry, 0, len(items))
	for _, it := range items {
		out = append(out, gen.StudentAttendanceEntry{
			ReportId:         it.ReportID,
			ReportDate:       toOpenAPIDate(it.ReportDate),
			ReportTypeName:   it.ReportTypeName,
			GroupName:        it.GroupName,
			State:            it.State,
			ReasonName:       it.ReasonName,
			Comment:          it.Comment,
			DocumentProvided: it.DocumentProvided,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}
