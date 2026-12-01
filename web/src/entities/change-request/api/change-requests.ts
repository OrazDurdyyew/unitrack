import { api, type components } from '@/shared/api';

export type ChangeRequest = components['schemas']['ChangeRequest'];
export type ChangeRequestStatus = components['schemas']['ChangeRequestStatus'];
export type CreateChangeRequestInput = components['schemas']['CreateChangeRequestInput'];

export async function listChangeRequests(status?: ChangeRequestStatus): Promise<ChangeRequest[]> {
  const { data, response } = await api.GET('/change-requests', {
    params: status ? { query: { status } } : {},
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
