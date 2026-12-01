package auth

import (
	"context"
	"slices"
)

// Role — системная роль пользователя (проектный документ §4.2).
type Role string

const (
	RoleSuperAdmin     Role = "super_admin"
	RoleAdmin          Role = "admin"
	RoleRector         Role = "rector"
	RoleProrector      Role = "prorector"
	RoleRectorateStaff Role = "rectorate_staff"
	RoleDean           Role = "dean"
	RoleViceDean       Role = "vice_dean"
	RoleTeacher        Role = "teacher"
)

// Scope — область видимости данных для роли.
type Scope string

const (
	ScopeAll       Scope = "all"
	ScopeFaculty   Scope = "faculty"
	ScopeOwnGroups Scope = "own_groups"
)

// Разрешения из единой матрицы «роль × действие × область» (проектный документ §4.2).
const (
	PermReportsCreate           = "reports:create"
	PermReportsSubmit           = "reports:submit"
	PermReportsRead             = "reports:read"
	PermReportsApproveDean      = "reports:approve_dean"
	PermReportsApproveRectorate = "reports:approve_rectorate"
	PermChangeRequestsCreate    = "change_requests:create"
	PermChangeRequestsDean      = "change_requests:resolve_dean"
	PermChangeRequestsRectorate = "change_requests:resolve_rectorate"
	PermStudentsRead            = "students:read"
	PermStudentsWrite           = "students:write"
	PermGroupsRead              = "groups:read"
	PermGroupsWrite             = "groups:write"
	PermCuratorsAssign          = "curators:assign"
	PermStructureWrite          = "structure:write"
	PermReasonsWrite            = "reasons:write"
	PermUsersRead               = "users:read"
	PermUsersWrite              = "users:write"
	PermCalendarWrite           = "calendar:write"
	PermAnalyticsRead           = "analytics:read"
	PermAuditRead               = "audit:read"
	PermAdminsManage            = "admins:manage"
)

var superAdminPermissions = append(slices.Clone(rectoratePermissions), PermAdminsManage)

var rectoratePermissions = []string{
	PermReportsCreate,
	PermReportsSubmit,
	PermReportsRead,
	PermReportsApproveDean,
	PermReportsApproveRectorate,
	PermChangeRequestsCreate,
	PermChangeRequestsDean,
	PermChangeRequestsRectorate,
	PermStudentsRead,
	PermStudentsWrite,
	PermGroupsRead,
	PermGroupsWrite,
	PermCuratorsAssign,
	PermStructureWrite,
	PermReasonsWrite,
	PermUsersRead,
	PermUsersWrite,
	PermCalendarWrite,
	PermAnalyticsRead,
	PermAuditRead,
}

var deanPermissions = []string{
	PermReportsCreate,
	PermReportsSubmit,
	PermReportsRead,
	PermReportsApproveDean,
	PermChangeRequestsCreate,
	PermChangeRequestsDean,
	PermStudentsRead,
	PermStudentsWrite,
	PermGroupsRead,
	PermGroupsWrite,
	PermCuratorsAssign,
	PermAnalyticsRead,
	PermAuditRead,
}

var viceDeanPermissions = []string{
	PermReportsCreate,
	PermReportsSubmit,
	PermReportsRead,
	PermChangeRequestsCreate,
	PermStudentsRead,
	PermStudentsWrite,
	PermGroupsRead,
	PermGroupsWrite,
	PermAnalyticsRead,
}

var teacherPermissions = []string{
	PermReportsRead,
	PermStudentsRead,
	PermGroupsRead,
	PermAnalyticsRead,
}

// PermissionsForRole возвращает копию списка разрешений для роли.
func PermissionsForRole(role Role) []string {
	switch role {
	case RoleSuperAdmin:
		return slices.Clone(superAdminPermissions)
	case RoleAdmin, RoleRector, RoleProrector, RoleRectorateStaff:
		return slices.Clone(rectoratePermissions)
	case RoleDean:
		return slices.Clone(deanPermissions)
	case RoleViceDean:
		return slices.Clone(viceDeanPermissions)
	case RoleTeacher:
		return slices.Clone(teacherPermissions)
	default:
		return []string{}
	}
}

// CanManageRole проверяет иерархию управления учётными записями (ADR 0013):
// назначать, изменять и деактивировать super_admin и admin может только super_admin.
func CanManageRole(actorRole, targetRole Role) bool {
	if targetRole == RoleSuperAdmin || targetRole == RoleAdmin {
		return actorRole == RoleSuperAdmin
	}
	return HasPermission(actorRole, PermUsersWrite)
}

// HasPermission проверяет, обладает ли роль указанным разрешением.
func HasPermission(role Role, perm string) bool {
	return slices.Contains(PermissionsForRole(role), perm)
}

// ScopeForRole возвращает область видимости данных для роли.
func ScopeForRole(role Role) Scope {
	switch role {
	case RoleSuperAdmin, RoleAdmin, RoleRector, RoleProrector, RoleRectorateStaff:
		return ScopeAll
	case RoleDean, RoleViceDean:
		return ScopeFaculty
	case RoleTeacher:
		return ScopeOwnGroups
	default:
		return ScopeOwnGroups
	}
}

type claimsKey struct{}

// WithClaims помещает данные аутентифицированного пользователя в контекст.
func WithClaims(ctx context.Context, c Claims) context.Context {
	return context.WithValue(ctx, claimsKey{}, c)
}

// ClaimsFromContext извлекает claims из контекста запроса.
func ClaimsFromContext(ctx context.Context) (Claims, bool) {
	c, ok := ctx.Value(claimsKey{}).(Claims)
	return c, ok
}
