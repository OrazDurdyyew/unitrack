import { api, downloadBinary, type components, type paths } from '@/shared/api';
import { todayAshgabatISO } from '@/shared/lib/date';

export type TodayAnalyticsResponse = components['schemas']['TodayAnalyticsResponse'];
export type FacultyAttendanceRow = components['schemas']['FacultyAttendanceRow'];
export type RiskStudentItem = components['schemas']['RiskStudentItem'];
export type DynamicsPoint = components['schemas']['DynamicsPoint'];
export type ReasonStatItem = components['schemas']['ReasonStatItem'];
export type OtherCommentItem = components['schemas']['OtherCommentItem'];
export type ReasonsSummaryResponse = components['schemas']['ReasonsSummaryResponse'];
export type DisciplineStatus = components['schemas']['DisciplineStatus'];
export type DisciplineItem = components['schemas']['DisciplineItem'];
export type DisciplineReturnEntry = components['schemas']['DisciplineReturnEntry'];
export type DisciplineSummaryResponse = components['schemas']['DisciplineSummaryResponse'];
export type AbsentStudentTodayItem = components['schemas']['AbsentStudentTodayItem'];
export type AbsentTodayResponse = components['schemas']['AbsentTodayResponse'];
export type ComparisonRow = components['schemas']['ComparisonRow'];
export type ComparisonResponse = components['schemas']['ComparisonResponse'];
export type AuditLogEntry = components['schemas']['AuditLogEntry'];
export type AuditLogListResponse = components['schemas']['AuditLogListResponse'];
export type ListAuditLogParams = NonNullable<paths['/audit']['get']['parameters']['query']>;

export async function getTodayAnalytics(
  date?: string,
  includeDrafts?: boolean,
): Promise<TodayAnalyticsResponse> {
  const query: { date?: string; include_drafts?: boolean } = {};
  if (date) query.date = date;
  if (includeDrafts !== undefined) query.include_drafts = includeDrafts;
  const { data, response } = await api.GET('/analytics/today', {
    params: Object.keys(query).length > 0 ? { query } : {},
  });
  if (data === undefined) throw new Error(`analytics_today_failed:${String(response.status)}`);
  return data;
}

export async function listAbsentToday(params?: {
  date?: string;
  facultyId?: string;
  groupId?: string;
  includeDrafts?: boolean;
}): Promise<AbsentTodayResponse> {
  const query: NonNullable<paths['/analytics/absent-today']['get']['parameters']['query']> = {};
  if (params?.date) query.date = params.date;
  if (params?.facultyId) query.faculty_id = params.facultyId;
  if (params?.groupId) query.group_id = params.groupId;
  if (params?.includeDrafts !== undefined) query.include_drafts = params.includeDrafts;
  const { data, response } = await api.GET('/analytics/absent-today', {
    params: Object.keys(query).length > 0 ? { query } : {},
  });
  if (data === undefined)
    throw new Error(`analytics_absent_today_failed:${String(response.status)}`);
  return data;
}

export async function getAnalyticsComparison(params: {
  dateFrom: string;
  dateTo: string;
  facultyId?: string;
  includeDrafts?: boolean;
}): Promise<ComparisonResponse> {
  const query: NonNullable<paths['/analytics/comparison']['get']['parameters']['query']> = {
    date_from: params.dateFrom,
    date_to: params.dateTo,
  };
  if (params.facultyId) query.faculty_id = params.facultyId;
  if (params.includeDrafts !== undefined) query.include_drafts = params.includeDrafts;
  const { data, response } = await api.GET('/analytics/comparison', {
    params: { query },
  });
  if (data === undefined) throw new Error(`analytics_comparison_failed:${String(response.status)}`);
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
  includeDrafts?: boolean,
): Promise<DynamicsPoint[]> {
  const query: { date_from: string; date_to: string; include_drafts?: boolean } = {
    date_from: dateFrom,
    date_to: dateTo,
  };
  if (includeDrafts !== undefined) query.include_drafts = includeDrafts;
  const { data, response } = await api.GET('/analytics/dynamics', {
    params: { query },
  });
  if (data === undefined) throw new Error(`analytics_dynamics_failed:${String(response.status)}`);
  return data.items;
}

export async function getAnalyticsReasons(
  dateFrom: string,
  dateTo: string,
  includeDrafts?: boolean,
): Promise<ReasonsSummaryResponse> {
  const query: { date_from: string; date_to: string; include_drafts?: boolean } = {
    date_from: dateFrom,
    date_to: dateTo,
  };
  if (includeDrafts !== undefined) query.include_drafts = includeDrafts;
  const { data, response } = await api.GET('/analytics/reasons', {
    params: { query },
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
  kind: 'today' | 'dynamics' | 'risk' | 'absent_today' | 'comparison';
  dateFrom?: string;
  dateTo?: string;
  facultyId?: string;
  includeDrafts?: boolean;
}): Promise<void> {
  const q = new URLSearchParams({ kind: params.kind });
  if (params.dateFrom) q.set('date_from', params.dateFrom);
  if (params.dateTo) q.set('date_to', params.dateTo);
  if (params.facultyId) q.set('faculty_id', params.facultyId);
  if (params.includeDrafts) q.set('include_drafts', 'true');
  const suffix = params.dateTo ?? todayAshgabatISO();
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
