import { api, downloadBinary, type components, type paths } from '@/shared/api';

export type TodayAnalyticsResponse = components['schemas']['TodayAnalyticsResponse'];
export type FacultyAttendanceRow = components['schemas']['FacultyAttendanceRow'];
export type RiskStudentItem = components['schemas']['RiskStudentItem'];
export type DynamicsPoint = components['schemas']['DynamicsPoint'];
export type ReasonStatItem = components['schemas']['ReasonStatItem'];
export type OtherCommentItem = components['schemas']['OtherCommentItem'];
export type ReasonsSummaryResponse = components['schemas']['ReasonsSummaryResponse'];
export type DisciplineStatus = components['schemas']['DisciplineStatus'];
export type DisciplineItem = components['schemas']['DisciplineItem'];
export type DisciplineSummaryResponse = components['schemas']['DisciplineSummaryResponse'];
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

export async function getAnalyticsDynamics(
  dateFrom: string,
  dateTo: string,
): Promise<DynamicsPoint[]> {
  const { data, response } = await api.GET('/analytics/dynamics', {
    params: { query: { date_from: dateFrom, date_to: dateTo } },
  });
  if (data === undefined) throw new Error(`analytics_dynamics_failed:${String(response.status)}`);
  return data.items;
}

export async function getAnalyticsReasons(
  dateFrom: string,
  dateTo: string,
): Promise<ReasonsSummaryResponse> {
  const { data, response } = await api.GET('/analytics/reasons', {
    params: { query: { date_from: dateFrom, date_to: dateTo } },
  });
  if (data === undefined) throw new Error(`analytics_reasons_failed:${String(response.status)}`);
  return data;
}

export async function getAnalyticsDiscipline(date?: string): Promise<DisciplineSummaryResponse> {
  const { data, response } = await api.GET('/analytics/discipline', {
    params: date ? { query: { date } } : {},
  });
  if (data === undefined) throw new Error(`analytics_discipline_failed:${String(response.status)}`);
  return data;
}

export async function exportAnalyticsXLSX(params: {
  kind: 'today' | 'dynamics' | 'risk';
  dateFrom?: string;
  dateTo?: string;
}): Promise<void> {
  const q = new URLSearchParams({ kind: params.kind });
  if (params.dateFrom) q.set('date_from', params.dateFrom);
  if (params.dateTo) q.set('date_to', params.dateTo);
  const suffix = params.dateTo ?? new Date().toISOString().slice(0, 10);
  await downloadBinary(
    `/analytics/export.xlsx?${q.toString()}`,
    `unitrack-${params.kind}-${suffix}.xlsx`,
  );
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
