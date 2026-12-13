import { api, type components } from '@/shared/api';

export type User = components['schemas']['User'];
export type CreateUserRequest = components['schemas']['CreateUserRequest'];
export type UpdateUserRequest = components['schemas']['UpdateUserRequest'];
export type HandoverUserRequest = components['schemas']['HandoverUserRequest'];
export type HandoverUserResponse = components['schemas']['HandoverUserResponse'];

const MAX_USER_PAGES = 50;

export async function listUsers(params?: {
  q?: string;
  role?: components['schemas']['UserRole'];
  faculty_id?: string;
  is_active?: boolean;
}): Promise<User[]> {
  const out: User[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < MAX_USER_PAGES; i++) {
    const query: {
      q?: string;
      role?: components['schemas']['UserRole'];
      faculty_id?: string;
      is_active?: boolean;
      limit: number;
      cursor?: string;
    } = {
      ...params,
      limit: 100,
    };
    if (cursor) query.cursor = cursor;
    const { data, response } = await api.GET('/users', {
      params: { query },
    });
    if (data === undefined) {
      throw new Error(`users_load_failed:${String(response.status)}`);
    }
    out.push(...data.items);
    if (!data.page.has_more || !data.page.next_cursor) break;
    cursor = data.page.next_cursor;
  }
  return out;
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

export async function handoverUser(
  id: string,
  body: HandoverUserRequest,
): Promise<HandoverUserResponse> {
  const { data, response } = await api.POST('/users/{id}/handover', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`user_handover_failed:${String(response.status)}`);
  }
  return data;
}

export async function changeUserPassword(
  id: string,
  newPassword: string,
  mustChangePassword?: boolean,
  currentPassword?: string,
): Promise<void> {
  const body: {
    new_password: string;
    must_change_password?: boolean;
    current_password?: string;
  } = {
    new_password: newPassword,
  };
  if (mustChangePassword !== undefined) {
    body.must_change_password = mustChangePassword;
  }
  if (currentPassword !== undefined) {
    body.current_password = currentPassword;
  }
  const { response } = await api.POST('/users/{id}/password', {
    params: { path: { id } },
    body,
  });
  if (!response.ok) {
    throw new Error(`password_change_failed:${String(response.status)}`);
  }
}
