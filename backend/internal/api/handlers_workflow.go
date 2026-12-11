package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	"github.com/OrazDurdyyew/unitrack/backend/internal/changerequests"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
)

// --- Reports & Report Types ---

func (s *Server) ListReportTypes(w http.ResponseWriter, r *http.Request) {
	if _, ok := platformauth.RequirePermission(w, r, ""); !ok {
		return
	}
	items, err := s.reports.ListTypes(r.Context())
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения типов отчётов", "")
		return
	}
	out := make([]gen.ReportType, 0, len(items))
	for _, rt := range items {
		out = append(out, gen.ReportType{
			Id:            rt.ID,
			Code:          rt.Code,
			Name:          rt.Name,
			ByShift:       rt.ByShift,
			DormitoryOnly: rt.DormitoryOnly,
			RequiresTitle: rt.RequiresTitle,
			ExpectedDaily: rt.ExpectedDaily,
			DueTime:       rt.DueTime,
			IsActive:      rt.IsActive,
		})
	}
	httpserver.WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (s *Server) ListReports(w http.ResponseWriter, r *http.Request, params gen.ListReportsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsRead)
	if !ok {
		return
	}
	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)

	var st *string
	if params.Status != nil {
		v := string(*params.Status)
		st = &v
	}
	facultyID := params.FacultyId
	var groupIDs []uuid.UUID
	filterByGroups := false
	scope := platformauth.ScopeForRole(claims.Role)
	switch scope {
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.ReportListResponse{Items: []gen.ReportSummary{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		if facultyID != nil && *facultyID != *fid {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчётам другого факультета", "")
			return
		}
		if params.GroupId != nil && !s.canAccessGroup(r.Context(), claims, *params.GroupId) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчётам группы другого факультета", "")
			return
		}
		facultyID = fid
	case platformauth.ScopeOwnGroups:
		if facultyID != nil {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчётам факультета", "")
			return
		}
		allowedMap, ids, err := s.allowedGroupIDs(r.Context(), claims)
		if err != nil {
			httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки области доступа", "")
			return
		}
		if params.GroupId != nil {
			if _, ok := allowedMap[*params.GroupId]; !ok {
				httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчётам чужой группы", "")
				return
			}
		}
		if len(ids) == 0 {
			httpserver.WriteJSON(w, http.StatusOK, gen.ReportListResponse{Items: []gen.ReportSummary{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		groupIDs = ids
		filterByGroups = true
	case platformauth.ScopeAll:
	}

	var dateFrom, dateTo *time.Time
	if params.DateFrom != nil {
		t := params.DateFrom.Time
		dateFrom = &t
	}
	if params.DateTo != nil {
		t := params.DateTo.Time
		dateTo = &t
	}
	items, hasMore, err := s.reports.ListFiltered(r.Context(), reports.ListFilter{
		Status:           st,
		FacultyID:        facultyID,
		GroupID:          params.GroupId,
		GroupIDs:         groupIDs,
		FilterByGroupIDs: filterByGroups,
		ReportTypeID:     params.ReportTypeId,
		DateFrom:         dateFrom,
		DateTo:           dateTo,
		Limit:            limit,
		Offset:           offset,
	})
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения отчётов", "")
		return
	}
	out := make([]gen.ReportSummary, 0, len(items))
	for _, sm := range items {
		out = append(out, mapReportSummary(sm))
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.ReportListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}

func (s *Server) CreateReport(w http.ResponseWriter, r *http.Request, _ gen.CreateReportParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsCreate)
	if !ok {
		return
	}
	authorID, err := uuid.Parse(claims.Subject)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusUnauthorized, "unauthorized", "Некорректный субъект токена", "")
		return
	}
	var body gen.CreateReportRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if !s.canAccessGroup(r.Context(), claims, body.GroupId) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к указанной группе", "")
		return
	}
	title := ""
	if body.Title != nil {
		title = *body.Title
	}
	id, err := s.reports.Create(r.Context(), reports.CreateInput{
		ID:           body.Id,
		ReportTypeID: body.ReportTypeId,
		GroupID:      body.GroupId,
		ReportDate:   body.ReportDate.Time,
		Title:        title,
		AuthorID:     authorID,
	})
	if err != nil {
		var dupErr *reports.AlreadyExistsError
		if errors.As(err, &dupErr) {
			httpserver.WriteProblem(w, r, http.StatusConflict, "report_exists", "Отчёт уже существует", dupErr.ExistingID.String())
			return
		}
		if errors.Is(err, reports.ErrAlreadyExists) {
			httpserver.WriteProblem(w, r, http.StatusConflict, "report_exists", "Отчёт уже существует", "")
			return
		}
		if errors.Is(err, reports.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
			return
		}
		if errors.Is(err, reports.ErrInvalidDate) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "invalid_date", "Недопустимая дата отчёта", "")
			return
		}
		if errors.Is(err, reports.ErrNotFound) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Учебная группа или тип отчёта не найдены или неактивны", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания отчёта", "")
		return
	}
	detail, err := s.reports.GetDetail(r.Context(), id)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения созданного отчёта", "")
		return
	}
	s.recordAudit(r, authorID, "created", "report", &id, map[string]any{
		"report_type_id": body.ReportTypeId,
		"group_id":       body.GroupId,
		"report_date":    body.ReportDate.String(),
	})
	httpserver.WriteJSON(w, http.StatusCreated, mapReportDetail(detail))
}

func (s *Server) GetReport(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsRead)
	if !ok {
		return
	}
	detail, err := s.reports.GetDetail(r.Context(), id)
	if errors.Is(err, reports.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Отчёт не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения отчёта", "")
		return
	}
	scope := platformauth.ScopeForRole(claims.Role)
	if scope == platformauth.ScopeFaculty && !canAccessFaculty(claims, detail.Report.FacultyID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчёту другого факультета", "")
		return
	}
	if scope == platformauth.ScopeOwnGroups && !s.canAccessGroup(r.Context(), claims, detail.Report.GroupID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчёту чужой группы", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapReportDetail(detail))
}

func (s *Server) DeleteReport(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsRead)
	if !ok {
		return
	}
	if !s.checkReportAccess(w, r, claims, id) {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	err := s.reports.Delete(r.Context(), id, actorID, claims.Role)
	if errors.Is(err, reports.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Отчёт не найден", "")
		return
	}
	if errors.Is(err, reports.ErrForbidden) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Удаление запрещено", "")
		return
	}
	if errors.Is(err, reports.ErrInvalidTransition) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "cannot_delete", "Можно удалять только черновики и возвращённые отчёты", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка удаления отчёта", "")
		return
	}
	s.recordAudit(r, actorID, "deleted", "report", &id, nil)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) UpdateReportItems(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.UpdateReportItemsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsRead)
	if !ok {
		return
	}
	if !s.checkReportAccess(w, r, claims, id) {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.UpdateReportItemsRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	patches := make([]reports.ItemPatch, 0, len(body.Items))
	for _, it := range body.Items {
		doc := it.DocumentProvided != nil && *it.DocumentProvided
		patches = append(patches, reports.ItemPatch{
			StudentID:        it.StudentId,
			State:            string(it.State),
			ReasonID:         it.ReasonId,
			Comment:          it.Comment,
			DocumentProvided: doc,
		})
	}
	diffs, err := s.reports.UpdateItems(r.Context(), id, actorID, claims.Role, patches)
	if errors.Is(err, reports.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
		return
	}
	if errors.Is(err, reports.ErrForbidden) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Редактирование запрещено", "")
		return
	}
	if errors.Is(err, reports.ErrInvalidTransition) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "report_approved", "Отчёт уже утверждён", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка обновления отчёта", "")
		return
	}
	if len(diffs) > 0 {
		s.recordAudit(r, actorID, "items_updated", "report", &id, diffs)
	}
	detail, err := s.reports.GetDetail(r.Context(), id)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения отчёта", "")
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapReportDetail(detail))
}

func (s *Server) SubmitReport(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.SubmitReportParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsSubmit)
	if !ok {
		return
	}
	if !s.checkReportAccess(w, r, claims, id) {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	nextStatus, err := s.reports.Submit(r.Context(), id, actorID, claims.Role)
	if err != nil {
		if errors.Is(err, reports.ErrHasUnmarked) || errors.Is(err, reports.ErrInvalidTransition) {
			httpserver.WriteProblem(w, r, http.StatusConflict, "cannot_submit", err.Error(), "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка отправки отчёта", "")
		return
	}
	detail, _ := s.reports.GetDetail(r.Context(), id)
	entityType := "report"
	s.recordAudit(r, actorID, "submitted", entityType, &id, map[string]string{"status": nextStatus})
	switch nextStatus {
	case reports.StatusAtDean:
		_ = s.notifications.NotifyRoles(r.Context(), []string{"dean"}, &detail.Report.FacultyID, "report_submitted", "Новый отчёт на утверждение", detail.Report.GroupName+" — "+detail.Report.ReportTypeName, &entityType, &id)
	case reports.StatusAtRectorate:
		_ = s.notifications.NotifyRoles(r.Context(), []string{"rector", "prorector", "rectorate_staff", "admin"}, nil, "report_submitted", "Отчёт поступил в ректорат", detail.Report.GroupName+" — "+detail.Report.ReportTypeName, &entityType, &id)
	}
	httpserver.WriteJSON(w, http.StatusOK, mapReportDetail(detail))
}

func (s *Server) ApproveReport(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.ApproveReportParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	if !s.checkReportAccess(w, r, claims, id) {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	nextStatus, err := s.reports.Approve(r.Context(), id, actorID, claims.Role)
	if err != nil {
		if errors.Is(err, reports.ErrForbidden) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав", "")
			return
		}
		if errors.Is(err, reports.ErrHasUnmarked) {
			httpserver.WriteProblem(w, r, http.StatusConflict, "has_unmarked", err.Error(), "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка утверждения отчёта", "")
		return
	}
	detail, _ := s.reports.GetDetail(r.Context(), id)
	entityType := "report"
	s.recordAudit(r, actorID, "approved", entityType, &id, map[string]string{"status": nextStatus})
	switch nextStatus {
	case reports.StatusAtRectorate:
		_ = s.notifications.NotifyRoles(r.Context(), []string{"rector", "prorector", "rectorate_staff", "admin"}, nil, "report_approved_dean", "Отчёт утверждён деканатом", detail.Report.GroupName+" — "+detail.Report.ReportTypeName, &entityType, &id)
	case reports.StatusApproved:
		_ = s.notifications.Create(r.Context(), detail.Report.AuthorID, "report_approved", "Отчёт утверждён", detail.Report.GroupName+" — "+detail.Report.ReportTypeName, &entityType, &id)
	}
	httpserver.WriteJSON(w, http.StatusOK, mapReportDetail(detail))
}

func (s *Server) ReturnReport(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.ReturnReportParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	if !s.checkReportAccess(w, r, claims, id) {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.ReturnReportRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if err := s.reports.Return(r.Context(), id, actorID, claims.Role, body.Comment); err != nil {
		if errors.Is(err, reports.ErrEmptyComment) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "comment_required", err.Error(), "")
			return
		}
		if errors.Is(err, reports.ErrForbidden) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка возврата отчёта", "")
		return
	}
	detail, _ := s.reports.GetDetail(r.Context(), id)
	entityType := "report"
	s.recordAudit(r, actorID, "returned", entityType, &id, map[string]string{"comment": body.Comment})
	_ = s.notifications.Create(r.Context(), detail.Report.AuthorID, "report_returned", "Отчёт возвращён на доработку", detail.Report.GroupName+": "+body.Comment, &entityType, &id)
	httpserver.WriteJSON(w, http.StatusOK, mapReportDetail(detail))
}

func (s *Server) BatchApproveReports(w http.ResponseWriter, r *http.Request, _ gen.BatchApproveReportsParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	actorID, _ := uuid.Parse(claims.Subject)
	var body gen.BatchApproveRequest
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	allowedIDs := make([]uuid.UUID, 0, len(body.ReportIds))
	deniedIDs := make([]uuid.UUID, 0)
	for _, rid := range body.ReportIds {
		if s.canAccessReport(r.Context(), claims, rid) {
			allowedIDs = append(allowedIDs, rid)
		} else {
			deniedIDs = append(deniedIDs, rid)
		}
	}
	approved, skipped := s.reports.BatchApprove(r.Context(), allowedIDs, actorID, claims.Role)
	skipped = append(skipped, deniedIDs...)
	httpserver.WriteJSON(w, http.StatusOK, gen.BatchApproveResponse{
		ApprovedIds: approved,
		SkippedIds:  skipped,
	})
}

// --- Change Requests ---

func (s *Server) ListChangeRequests(w http.ResponseWriter, r *http.Request, params gen.ListChangeRequestsParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermReportsRead)
	if !ok {
		return
	}
	limit := normalizePageLimit(params.Limit)
	offset := parseOffsetCursor(params.Cursor)
	var st *string
	if params.Status != nil {
		v := string(*params.Status)
		st = &v
	}

	uid := claimsUserID(claims)
	filter := changerequests.ListFilter{
		Status:   st,
		ReportID: params.ReportId,
		Limit:    limit,
		Offset:   offset,
	}
	switch claims.Role {
	case platformauth.RoleTeacher:
		httpserver.WriteJSON(w, http.StatusOK, gen.ChangeRequestListResponse{Items: []gen.ChangeRequest{}, Page: gen.PageInfo{HasMore: false}})
		return
	case platformauth.RoleViceDean:
		filter.AuthorID = &uid
	case platformauth.RoleDean:
		fid := claimsFacultyID(claims)
		if fid == nil {
			httpserver.WriteJSON(w, http.StatusOK, gen.ChangeRequestListResponse{Items: []gen.ChangeRequest{}, Page: gen.PageInfo{HasMore: false}})
			return
		}
		filter.FacultyID = fid
	case platformauth.RoleAdmin, platformauth.RoleRector, platformauth.RoleProrector, platformauth.RoleRectorateStaff:
	default:
		httpserver.WriteJSON(w, http.StatusOK, gen.ChangeRequestListResponse{Items: []gen.ChangeRequest{}, Page: gen.PageInfo{HasMore: false}})
		return
	}

	items, hasMore, err := s.changeRequests.ListFilteredPaginated(r.Context(), filter)
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения запросов на изменение", "")
		return
	}
	out := make([]gen.ChangeRequest, 0, len(items))
	for _, cr := range items {
		out = append(out, mapChangeRequest(cr))
	}
	httpserver.WriteJSON(w, http.StatusOK, gen.ChangeRequestListResponse{
		Items: out,
		Page:  gen.PageInfo{HasMore: hasMore, NextCursor: makeNextCursor(offset, len(out), hasMore)},
	})
}

func (s *Server) CreateChangeRequest(w http.ResponseWriter, r *http.Request, _ gen.CreateChangeRequestParams) {
	claims, ok := platformauth.RequirePermission(w, r, platformauth.PermChangeRequestsCreate)
	if !ok {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.CreateChangeRequestInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	if !s.checkReportAccess(w, r, claims, body.ReportId) {
		return
	}
	patches := make([]changerequests.ItemPatch, 0, len(body.Items))
	for _, it := range body.Items {
		doc := it.DocumentProvided != nil && *it.DocumentProvided
		patches = append(patches, changerequests.ItemPatch{
			StudentID:        it.StudentId,
			State:            string(it.State),
			ReasonID:         it.ReasonId,
			Comment:          it.Comment,
			DocumentProvided: doc,
		})
	}
	res, err := s.changeRequests.Create(r.Context(), body.ReportId, actorID, body.Reason, patches)
	if errors.Is(err, changerequests.ErrValidation) {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
		return
	}
	if errors.Is(err, changerequests.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Отчёт не найден", "")
		return
	}
	if errors.Is(err, changerequests.ErrReportEditable) {
		httpserver.WriteProblem(w, r, http.StatusConflict, "report_editable", err.Error(), "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка создания запроса на изменение", "")
		return
	}
	entityType := "change_request"
	s.recordAudit(r, actorID, "created", entityType, &res.ID, map[string]any{"report_id": body.ReportId, "reason": body.Reason})
	if res.TargetStage == "dean" {
		_ = s.notifications.NotifyRoles(r.Context(), []string{"dean"}, &res.FacultyID, "change_request_created", "Новый запрос на изменение", body.Reason, &entityType, &res.ID)
	} else {
		_ = s.notifications.NotifyRoles(r.Context(), []string{"rector", "prorector", "rectorate_staff", "admin"}, nil, "change_request_created", "Новый запрос на изменение", body.Reason, &entityType, &res.ID)
	}
	sm, err := s.changeRequests.GetSummary(r.Context(), res.ID)
	if err != nil {
		httpserver.WriteJSON(w, http.StatusCreated, map[string]any{"id": res.ID, "status": "pending"})
		return
	}
	httpserver.WriteJSON(w, http.StatusCreated, mapChangeRequest(sm))
}

func (s *Server) ApproveChangeRequest(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.ApproveChangeRequestParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	reportID, err := s.changeRequests.GetReportID(r.Context(), id)
	if errors.Is(err, changerequests.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Запрос на изменение не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения запроса на изменение", "")
		return
	}
	if !s.checkReportAccess(w, r, claims, reportID) {
		return
	}
	actorID := claimsUserID(claims)
	res, err := s.changeRequests.Approve(r.Context(), id, actorID, claims.Role)
	if err != nil {
		if errors.Is(err, changerequests.ErrValidation) {
			httpserver.WriteProblem(w, r, http.StatusBadRequest, "validation_error", "Ошибка валидации", err.Error())
			return
		}
		if errors.Is(err, changerequests.ErrForbidden) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusConflict, "cannot_approve", err.Error(), "")
		return
	}
	entityType := "change_request"
	s.recordAudit(r, actorID, "approved", entityType, &id, nil)
	_ = s.notifications.Create(r.Context(), res.AuthorID, "change_request_resolved", "Запрос на изменение утверждён", "Изменения применены к отчёту", &entityType, &id)
	sm, err := s.changeRequests.GetSummary(r.Context(), id)
	if err != nil {
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "approved"})
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapChangeRequest(sm))
}

func (s *Server) RejectChangeRequest(w http.ResponseWriter, r *http.Request, id openapi_types.UUID, _ gen.RejectChangeRequestParams) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	reportID, err := s.changeRequests.GetReportID(r.Context(), id)
	if errors.Is(err, changerequests.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Запрос на изменение не найден", "")
		return
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка чтения запроса на изменение", "")
		return
	}
	if !s.checkReportAccess(w, r, claims, reportID) {
		return
	}
	actorID := claimsUserID(claims)
	var body gen.RejectChangeRequestInput
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "bad_request", "Некорректный JSON", "")
		return
	}
	res, err := s.changeRequests.Reject(r.Context(), id, actorID, claims.Role, body.Comment)
	if err != nil {
		if errors.Is(err, changerequests.ErrForbidden) {
			httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Недостаточно прав", "")
			return
		}
		httpserver.WriteProblem(w, r, http.StatusBadRequest, "cannot_reject", err.Error(), "")
		return
	}
	entityType := "change_request"
	s.recordAudit(r, actorID, "returned", entityType, &id, map[string]string{"comment": body.Comment})
	_ = s.notifications.Create(r.Context(), res.AuthorID, "change_request_resolved", "Запрос на изменение отклонён", body.Comment, &entityType, &id)
	sm, err := s.changeRequests.GetSummary(r.Context(), id)
	if err != nil {
		httpserver.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "status": "rejected"})
		return
	}
	httpserver.WriteJSON(w, http.StatusOK, mapChangeRequest(sm))
}

func mapChangeRequest(cr changerequests.Summary) gen.ChangeRequest {
	changes := make([]gen.ChangeRequestItem, 0, len(cr.Changes))
	for _, ch := range cr.Changes {
		changes = append(changes, gen.ChangeRequestItem{
			StudentId:        ch.StudentID,
			StudentName:      ch.StudentName,
			State:            gen.AttendanceState(ch.State),
			ReasonId:         ch.ReasonID,
			ReasonName:       ch.ReasonName,
			Comment:          ch.Comment,
			DocumentProvided: ch.DocumentProvided,
		})
	}
	return gen.ChangeRequest{
		Id:              cr.ID,
		ReportId:        cr.ReportID,
		AuthorId:        cr.AuthorID,
		AuthorName:      cr.AuthorName,
		TargetStage:     gen.ChangeRequestTargetStage(cr.TargetStage),
		Status:          gen.ChangeRequestStatus(cr.Status),
		Reason:          cr.Reason,
		DecisionComment: cr.DecisionComment,
		ResolvedByName:  cr.ResolvedByName,
		ResolvedAt:      cr.ResolvedAt,
		ChangesCount:    cr.ChangesCount,
		Changes:         &changes,
		CreatedAt:       cr.CreatedAt,
	}
}

func (s *Server) MarkNotificationRead(w http.ResponseWriter, r *http.Request, id openapi_types.UUID) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	uid, _ := uuid.Parse(claims.Subject)
	_ = s.notifications.MarkRead(r.Context(), uid, id)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) MarkAllNotificationsRead(w http.ResponseWriter, r *http.Request) {
	claims, ok := platformauth.RequirePermission(w, r, "")
	if !ok {
		return
	}
	uid, _ := uuid.Parse(claims.Subject)
	_ = s.notifications.MarkAllRead(r.Context(), uid)
	w.WriteHeader(http.StatusNoContent)
}

func mapReportSummary(sm reports.Summary) gen.ReportSummary {
	return gen.ReportSummary{
		Id:             sm.ID,
		ReportTypeId:   sm.ReportTypeID,
		ReportTypeName: sm.ReportTypeName,
		GroupId:        sm.GroupID,
		GroupName:      sm.GroupName,
		FacultyId:      sm.FacultyID,
		ReportDate:     toOpenAPIDate(sm.ReportDate),
		Shift:          gen.StudyShift(sm.Shift),
		Title:          sm.Title,
		AuthorId:       sm.AuthorID,
		AuthorName:     sm.AuthorName,
		Status:         gen.ReportStatus(sm.Status),
		ReturnComment:  sm.ReturnComment,
		TotalCount:     sm.TotalCount,
		PresentCount:   sm.PresentCount,
		AbsentCount:    sm.AbsentCount,
		UnmarkedCount:  sm.UnmarkedCount,
		SubmittedAt:    sm.SubmittedAt,
		ApprovedAt:     sm.ApprovedAt,
		CreatedAt:      sm.CreatedAt,
		UpdatedAt:      sm.UpdatedAt,
	}
}

func mapReportDetail(d reports.Detail) gen.ReportDetail {
	items := make([]gen.ReportItem, 0, len(d.Items))
	for _, it := range d.Items {
		items = append(items, gen.ReportItem{
			Id:               it.ID,
			StudentId:        it.StudentID,
			StudentName:      it.StudentName,
			IsGroupLeader:    it.IsGroupLeader,
			State:            gen.AttendanceState(it.State),
			ReasonId:         it.ReasonID,
			ReasonName:       it.ReasonName,
			Comment:          it.Comment,
			DocumentProvided: it.DocumentProvided,
		})
	}
	hist := make([]gen.ReportHistoryEntry, 0, len(d.History))
	for _, h := range d.History {
		var diffPtr *[]gen.ReportHistoryDiffItem
		if len(h.Diff) > 0 {
			diffItems := make([]gen.ReportHistoryDiffItem, 0, len(h.Diff))
			for _, di := range h.Diff {
				diffItems = append(diffItems, gen.ReportHistoryDiffItem{
					StudentId:   di.StudentID,
					StudentName: di.StudentName,
					Field:       di.Field,
					OldValue:    di.OldValue,
					NewValue:    di.NewValue,
				})
			}
			diffPtr = &diffItems
		}
		hist = append(hist, gen.ReportHistoryEntry{
			Id:        h.ID,
			ActorId:   h.ActorID,
			ActorName: h.ActorName,
			Action:    h.Action,
			Comment:   h.Comment,
			Diff:      diffPtr,
			CreatedAt: h.CreatedAt,
		})
	}
	return gen.ReportDetail{
		Report:  mapReportSummary(d.Report),
		Items:   items,
		History: hist,
	}
}
