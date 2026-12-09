import { api, type components } from '@/shared/api';

export type AbsenceReason = components['schemas']['AbsenceReason'];
export type CreateAbsenceReasonRequest = components['schemas']['CreateAbsenceReasonRequest'];
export type UpdateAbsenceReasonRequest = components['schemas']['UpdateAbsenceReasonRequest'];

export async function listAbsenceReasons(includeInactive = false): Promise<AbsenceReason[]> {
  const { data, response } = await api.GET('/absence-reasons', {
    params: { query: { include_inactive: includeInactive } },
  });
  if (data === undefined) throw new Error(`reasons_load_failed:${String(response.status)}`);
  return data.items;
}

export async function createAbsenceReason(
  body: CreateAbsenceReasonRequest,
): Promise<AbsenceReason> {
  const { data, response } = await api.POST('/absence-reasons', { body });
  if (data === undefined) throw new Error(`reason_create_failed:${String(response.status)}`);
  return data;
}

export async function updateAbsenceReason(
  id: string,
  body: UpdateAbsenceReasonRequest,
): Promise<AbsenceReason> {
  const { data, response } = await api.PATCH('/absence-reasons/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) throw new Error(`reason_update_failed:${String(response.status)}`);
  return data;
}

export async function deleteAbsenceReason(id: string): Promise<void> {
  const { response } = await api.DELETE('/absence-reasons/{id}', {
    params: { path: { id } },
  });
  if (!response.ok) throw new Error(`reason_delete_failed:${String(response.status)}`);
}
