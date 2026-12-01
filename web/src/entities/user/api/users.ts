import { api, type components } from '@/shared/api';

export type User = components['schemas']['User'];
export type CreateUserRequest = components['schemas']['CreateUserRequest'];
export type UpdateUserRequest = components['schemas']['UpdateUserRequest'];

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
