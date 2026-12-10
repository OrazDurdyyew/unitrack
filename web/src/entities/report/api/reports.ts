import { api, type components, type paths } from '@/shared/api';

export type ReportType = components['schemas']['ReportType'];
export type ReportStatus = components['schemas']['ReportStatus'];
export type AttendanceState = components['schemas']['AttendanceState'];
export type ReportSummary = components['schemas']['ReportSummary'];
export type ReportListResponse = components['schemas']['ReportListResponse'];
export type ListReportsParams = NonNullable<paths['/reports']['get']['parameters']['query']>;
export type ReportItem = components['schemas']['ReportItem'];
export type ReportHistoryDiffItem = components['schemas']['ReportHistoryDiffItem'];
export type ReportHistoryEntry = components['schemas']['ReportHistoryEntry'];
export type ReportDetail = components['schemas']['ReportDetail'];
export type CreateReportRequest = components['schemas']['CreateReportRequest'];
export type UpdateReportItemPatch = components['schemas']['UpdateReportItemPatch'];
export type BatchApproveResponse = components['schemas']['BatchApproveResponse'];

export async function listReportTypes(): Promise<ReportType[]> {
  const { data, response } = await api.GET('/report-types');
  if (data === undefined) throw new Error(`report_types_failed:${String(response.status)}`);
  return data.items;
}

export async function listReportsPage(params?: ListReportsParams): Promise<ReportListResponse> {
  const { data, response } = await api.GET('/reports', {
    params: params ? { query: params } : {},
  });
  if (data === undefined) throw new Error(`reports_load_failed:${String(response.status)}`);
  return data;
}

export async function listReports(params?: ListReportsParams): Promise<ReportSummary[]> {
  const res = await listReportsPage(params);
  return res.items;
}

const MAX_REPORT_PAGES = 50;

export async function listAllReports(
  params?: Omit<ListReportsParams, 'cursor' | 'limit'>,
): Promise<ReportSummary[]> {
  const out: ReportSummary[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < MAX_REPORT_PAGES; i++) {
    const query: ListReportsParams = { ...params, limit: 100 };
    if (cursor) query.cursor = cursor;
    const res = await listReportsPage(query);
    out.push(...res.items);
    if (!res.page.has_more || !res.page.next_cursor) break;
    cursor = res.page.next_cursor;
  }
  return out;
}

export async function getReport(id: string): Promise<ReportDetail> {
  const { data, response } = await api.GET('/reports/{id}', { params: { path: { id } } });
  if (data === undefined) throw new Error(`report_load_failed:${String(response.status)}`);
  return data;
}

export async function createReport(body: CreateReportRequest): Promise<ReportDetail> {
  const { data, error, response } = await api.POST('/reports', { body });
  if (data === undefined) {
    if (response.status === 409 && error.detail) {
      throw new Error(`report_exists:${error.detail}`);
    }
    if (response.status === 400 && (error.detail ?? error.title)) {
      throw new Error(`report_validation:${error.detail ?? error.title}`);
    }
    throw new Error(`report_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateReportItems(
  id: string,
  items: UpdateReportItemPatch[],
): Promise<ReportDetail> {
  const { data, response } = await api.PATCH('/reports/{id}/items', {
    params: { path: { id } },
    body: { items },
  });
  if (data === undefined) throw new Error(`report_update_failed:${String(response.status)}`);
  return data;
}

export async function submitReport(id: string): Promise<ReportDetail> {
  const { data, response } = await api.POST('/reports/{id}/submit', {
    params: { path: { id } },
  });
  if (data === undefined) throw new Error(`report_submit_failed:${String(response.status)}`);
  return data;
}

export async function approveReport(id: string): Promise<ReportDetail> {
  const { data, response } = await api.POST('/reports/{id}/approve', {
    params: { path: { id } },
  });
  if (data === undefined) throw new Error(`report_approve_failed:${String(response.status)}`);
  return data;
}

export async function returnReport(id: string, comment: string): Promise<ReportDetail> {
  const { data, response } = await api.POST('/reports/{id}/return', {
    params: { path: { id } },
    body: { comment },
  });
  if (data === undefined) throw new Error(`report_return_failed:${String(response.status)}`);
  return data;
}

export async function batchApproveReports(reportIds: string[]): Promise<BatchApproveResponse> {
  const { data, response } = await api.POST('/reports/batch-approve', {
    body: { report_ids: reportIds },
  });
  if (data === undefined) throw new Error(`batch_approve_failed:${String(response.status)}`);
  return data;
}

export async function deleteReport(id: string): Promise<void> {
  const { response } = await api.DELETE('/reports/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) throw new Error(`report_delete_failed:${String(response.status)}`);
}
