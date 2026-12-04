import { api, type components, type paths } from '@/shared/api';

export type TodayAnalyticsResponse = components['schemas']['TodayAnalyticsResponse'];
export type FacultyAttendanceRow = components['schemas']['FacultyAttendanceRow'];
export type RiskStudentItem = components['schemas']['RiskStudentItem'];
export type AuditLogEntry = components['schemas']['AuditLogEntry'];
export type AuditLogListResponse = components['schemas']['AuditLogListResponse'];
export type ListAuditLogParams = NonNullable<paths['/audit']['get']['parameters']['query']>;

export async function getTodayAnalytics(date?: string): Promise<TodayAnalyticsResponse> {
  const { data, response } = await api.GET('/analytics/today', {
    params: date ? { query: { date } } : {},
  });
  if (data === undefined) throw new Error(`analytics_today_failed:${String(response.status)}`);
  return data;
}

export async function listRiskStudents(params: {
  date_from: string;
  date_to: string;
  min_absences?: number;
}): Promise<RiskStudentItem[]> {
  const { data, response } = await api.GET('/analytics/risk-students', {
    params: { query: params },
  });
  if (data === undefined) throw new Error(`risk_students_failed:${String(response.status)}`);
  return data.items;
}

export async function listAuditLogPage(params?: ListAuditLogParams): Promise<AuditLogListResponse> {
  const { data, response } = await api.GET('/audit', {
    params: params ? { query: params } : {},
  });
  if (data === undefined) throw new Error(`audit_log_failed:${String(response.status)}`);
  return data;
}

export async function listAuditLog(): Promise<AuditLogEntry[]> {
  const res = await listAuditLogPage();
  return res.items;
}
