import { api, type components } from '@/shared/api';

export type ChangeRequest = components['schemas']['ChangeRequest'];
export type ChangeRequestItem = components['schemas']['ChangeRequestItem'];
export type ChangeRequestStatus = components['schemas']['ChangeRequestStatus'];
export type CreateChangeRequestInput = components['schemas']['CreateChangeRequestInput'];

export async function listChangeRequests(params?: {
  status?: ChangeRequestStatus | undefined;
  report_id?: string | undefined;
}): Promise<ChangeRequest[]> {
  const query: { status?: ChangeRequestStatus; report_id?: string } = {};
  if (params?.status) query.status = params.status;
  if (params?.report_id) query.report_id = params.report_id;
  const { data, response } = await api.GET('/change-requests', {
    params: Object.keys(query).length > 0 ? { query } : {},
  });
  if (data === undefined) throw new Error(`change_requests_failed:${String(response.status)}`);
  return data.items;
}

export async function createChangeRequest(body: CreateChangeRequestInput): Promise<ChangeRequest> {
  const { data, response } = await api.POST('/change-requests', { body });
  if (data === undefined)
    throw new Error(`change_request_create_failed:${String(response.status)}`);
  return data;
}

export async function approveChangeRequest(id: string): Promise<ChangeRequest> {
  const { data, response } = await api.POST('/change-requests/{id}/approve', {
    params: { path: { id } },
  });
  if (data === undefined)
    throw new Error(`change_request_approve_failed:${String(response.status)}`);
  return data;
}

export async function rejectChangeRequest(id: string, comment: string): Promise<ChangeRequest> {
  const { data, response } = await api.POST('/change-requests/{id}/reject', {
    params: { path: { id } },
    body: { comment },
  });
  if (data === undefined)
    throw new Error(`change_request_reject_failed:${String(response.status)}`);
  return data;
}
