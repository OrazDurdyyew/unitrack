import { api, requestJson, type components } from '@/shared/api';

export type User = components['schemas']['User'];
export type CreateUserRequest = components['schemas']['CreateUserRequest'];
export type UpdateUserRequest = components['schemas']['UpdateUserRequest'];

export interface HandoverUserRequest {
  to_user_id?: string | null;
  new_username?: string;
  new_full_name?: string;
  new_password?: string;
  must_change_password?: boolean;
}

export interface HandoverUserResponse {
  deactivated_user: User;
  new_user: User;
  groups_transferred: number;
  drafts_transferred: number;
}

export async function listUsers(params?: { q?: string }): Promise<User[]> {
  const { data, response } = await api.GET('/users', {
    params: params ? { query: params } : {},
  });
  if (data === undefined) {
    throw new Error(`users_load_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createUser(body: CreateUserRequest): Promise<User> {
  const { data, response } = await api.POST('/users', { body });
  if (data === undefined) {
    throw new Error(`user_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateUser(id: string, body: UpdateUserRequest): Promise<User> {
  const { data, response } = await api.PATCH('/users/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`user_update_failed:${String(response.status)}`);
  }
  return data;
}

export function handoverUser(id: string, body: HandoverUserRequest): Promise<HandoverUserResponse> {
  return requestJson<HandoverUserResponse>(`/users/${id}/handover`, {
    method: 'POST',
    body,
  });
}

export async function changeUserPassword(
  id: string,
  newPassword: string,
  mustChangePassword?: boolean,
): Promise<void> {
  const body: { new_password: string; must_change_password?: boolean } = {
    new_password: newPassword,
  };
  if (mustChangePassword !== undefined) {
    body.must_change_password = mustChangePassword;
  }
  const { response } = await api.POST('/users/{id}/password', {
    params: { path: { id } },
    body,
  });
  if (!response.ok) {
    throw new Error(`password_change_failed:${String(response.status)}`);
  }
}
