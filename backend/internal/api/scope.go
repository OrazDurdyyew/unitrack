package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/OrazDurdyyew/unitrack/backend/internal/api/gen"
	platformauth "github.com/OrazDurdyyew/unitrack/backend/internal/platform/auth"
	"github.com/OrazDurdyyew/unitrack/backend/internal/platform/httpserver"
	"github.com/OrazDurdyyew/unitrack/backend/internal/reports"
	"github.com/OrazDurdyyew/unitrack/backend/internal/students"
)

func claimsUserID(claims platformauth.Claims) uuid.UUID {
	id, _ := uuid.Parse(claims.Subject)
	return id
}

func claimsFacultyID(claims platformauth.Claims) *uuid.UUID {
	if claims.FacultyID == nil || *claims.FacultyID == "" {
		return nil
	}
	id, err := uuid.Parse(*claims.FacultyID)
	if err != nil {
		return nil
	}
	return &id
}

func canAccessFaculty(claims platformauth.Claims, facultyID uuid.UUID) bool {
	switch platformauth.ScopeForRole(claims.Role) {
	case platformauth.ScopeAll:
		return true
	case platformauth.ScopeFaculty:
		fid := claimsFacultyID(claims)
		return fid != nil && *fid == facultyID
	case platformauth.ScopeOwnGroups:
		return false
	}
	return false
}

// allowedGroupIDs возвращает множество и список идентификаторов групп в области видимости пользователя.
// Возвращает nil, nil, если роль имеет доступ ко всему институту (ScopeAll).
func (s *Server) allowedGroupIDs(ctx context.Context, claims platformauth.Claims) (map[uuid.UUID]struct{}, []uuid.UUID, error) {
	scope := platformauth.ScopeForRole(claims.Role)
	if scope == platformauth.ScopeAll {
		return nil, nil, nil
	}

	var fid, curatorID *uuid.UUID
	switch scope {
	case platformauth.ScopeFaculty:
		fid = claimsFacultyID(claims)
		if fid == nil {
			return map[uuid.UUID]struct{}{}, []uuid.UUID{}, nil
		}
	case platformauth.ScopeOwnGroups:
		uid := claimsUserID(claims)
		curatorID = &uid
	case platformauth.ScopeAll:
		return nil, nil, nil
	}

	ids, err := s.structure.ListAllowedGroupIDs(ctx, fid, curatorID)
	if err != nil {
		return nil, nil, err
	}
	allowed := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		allowed[id] = struct{}{}
	}
	return allowed, ids, nil
}

func (s *Server) canAccessGroup(ctx context.Context, claims platformauth.Claims, groupID uuid.UUID) bool {
	allowed, _, err := s.allowedGroupIDs(ctx, claims)
	if err != nil {
		return false
	}
	if allowed == nil {
		return true
	}
	_, ok := allowed[groupID]
	return ok
}

func (s *Server) canAccessReport(ctx context.Context, claims platformauth.Claims, reportID uuid.UUID) bool {
	scope := platformauth.ScopeForRole(claims.Role)
	if scope == platformauth.ScopeAll {
		return true
	}
	detail, err := s.reports.GetDetail(ctx, reportID)
	if err != nil {
		return false
	}
	if scope == platformauth.ScopeFaculty {
		return canAccessFaculty(claims, detail.Report.FacultyID)
	}
	return s.canAccessGroup(ctx, claims, detail.Report.GroupID)
}

func (s *Server) checkReportAccess(w http.ResponseWriter, r *http.Request, claims platformauth.Claims, reportID uuid.UUID) bool {
	scope := platformauth.ScopeForRole(claims.Role)
	if scope == platformauth.ScopeAll {
		return true
	}
	detail, err := s.reports.GetDetail(r.Context(), reportID)
	if errors.Is(err, reports.ErrNotFound) {
		httpserver.WriteProblem(w, r, http.StatusNotFound, "not_found", "Отчёт не найден", "")
		return false
	}
	if err != nil {
		httpserver.WriteProblem(w, r, http.StatusInternalServerError, "internal_error", "Ошибка проверки доступа к отчёту", "")
		return false
	}
	if scope == platformauth.ScopeFaculty && !canAccessFaculty(claims, detail.Report.FacultyID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчёту другого факультета", "")
		return false
	}
	if scope == platformauth.ScopeOwnGroups && !s.canAccessGroup(r.Context(), claims, detail.Report.GroupID) {
		httpserver.WriteProblem(w, r, http.StatusForbidden, "forbidden", "Нет доступа к отчёту чужой группы", "")
		return false
	}
	return true
}

func mapStudentScoped(st students.Student, allowed map[uuid.UUID]struct{}) gen.Student {
	phone := st.Phone
	if allowed != nil {
		if _, ok := allowed[st.GroupID]; !ok {
			phone = nil
		}
	}
	var customFields *map[string]any
	if len(st.CustomFields) > 0 {
		cf := st.CustomFields
		customFields = &cf
	}
	return gen.Student{
		Id:                st.ID,
		FullName:          st.FullName,
		StudentCardNumber: st.StudentCardNumber,
		GroupId:           st.GroupID,
		IsGroupLeader:     st.IsGroupLeader,
		DormitoryId:       st.DormitoryID,
		DormitoryRoom:     st.DormitoryRoom,
		Phone:             phone,
		Status:            gen.StudentStatus(st.Status),
		IsActive:          st.IsActive,
		CustomFields:      customFields,
	}
}

func requestDeviceInfo(r *http.Request) *string {
	ua := strings.TrimSpace(r.UserAgent())
	if ua == "" {
		return nil
	}
	if len(ua) > 256 {
		ua = ua[:256]
	}
	return &ua
}

func (s *Server) recordAudit(r *http.Request, actorID uuid.UUID, action, entityType string, entityID *uuid.UUID, newVal any) {
	// Ошибка записи аудита не прерывает основную операцию, но device_info сохраняется единообразно.
	_ = s.audit.RecordWithDevice(r.Context(), actorID, requestDeviceInfo(r), action, entityType, entityID, nil, newVal)
}

func normalizePageLimit(limit *int) int {
	if limit == nil || *limit <= 0 {
		return 50
	}
	if *limit > 100 {
		return 100
	}
	return *limit
}

func parseOffsetCursor(cursor *string) int {
	if cursor == nil {
		return 0
	}
	v, err := strconv.Atoi(strings.TrimSpace(*cursor))
	if err != nil || v < 0 {
		return 0
	}
	return v
}

func makeNextCursor(offset, count int, hasMore bool) *string {
	if !hasMore {
		return nil
	}
	v := strconv.Itoa(offset + count)
	return &v
}
