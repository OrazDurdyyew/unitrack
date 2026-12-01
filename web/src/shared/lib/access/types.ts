// Разрешения из матрицы «роль × действие × область» (проектный документ §4.2).
// Сервер отдаёт фактический список в GET /me; клиент строит интерфейс по нему, не по роли.
export type KnownPermission =
  | 'reports:create'
  | 'reports:submit'
  | 'reports:read'
  | 'reports:approve_dean'
  | 'reports:approve_rectorate'
  | 'change_requests:create'
  | 'change_requests:resolve_dean'
  | 'change_requests:resolve_rectorate'
  | 'students:read'
  | 'students:write'
  | 'groups:read'
  | 'groups:write'
  | 'curators:assign'
  | 'structure:write'
  | 'reasons:write'
  | 'users:read'
  | 'users:write'
  | 'calendar:write'
  | 'analytics:read'
  | 'audit:read'
  | 'admins:manage';

export type Permission = KnownPermission | (string & {});
