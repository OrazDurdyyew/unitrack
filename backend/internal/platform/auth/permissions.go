package auth

import (
	"context"
	"slices"
	"sync"
)

var (
	overridesMu   sync.RWMutex
	roleOverrides = map[Role][]string{}
)

// SetRolePermissionsOverride задаёт переопределение списка прав для роли в рантайме (ADR 0015).
func SetRolePermissionsOverride(role Role, perms []string) {
	overridesMu.Lock()
	defer overridesMu.Unlock()
	roleOverrides[role] = slices.Clone(perms)
}

// ClearRolePermissionsOverrides сбрасывает все переопределения прав (используется в тестах).
func ClearRolePermissionsOverrides() {
	overridesMu.Lock()
	defer overridesMu.Unlock()
	roleOverrides = map[Role][]string{}
}

// Role — системная роль пользователя (проектный документ §4.2).
type Role string

const (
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

var adminPermissions = append(slices.Clone(rectoratePermissions), PermAdminsManage)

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

// PermissionsForRole возвращает копию списка разрешений для роли (с учётом настроек в БД).
func PermissionsForRole(role Role) []string {
	overridesMu.RLock()
	if custom, ok := roleOverrides[role]; ok {
		overridesMu.RUnlock()
		return slices.Clone(custom)
	}
	overridesMu.RUnlock()

	switch role {
	case RoleAdmin:
		return slices.Clone(adminPermissions)
	case RoleRector, RoleProrector, RoleRectorateStaff:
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

// CanManageRole проверяет иерархию управления учётными записями (ADR 0014):
// назначать, изменять и деактивировать admin может любой admin.
func CanManageRole(actorRole, targetRole Role) bool {
	if targetRole == RoleAdmin {
		return actorRole == RoleAdmin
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
	case RoleAdmin, RoleRector, RoleProrector, RoleRectorateStaff:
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
