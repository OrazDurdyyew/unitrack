import { api, type components, type paths } from '@/shared/api';

export type Student = components['schemas']['Student'];
export type StudentStatus = components['schemas']['StudentStatus'];
export type StudentListResponse = components['schemas']['StudentListResponse'];
export type StudentGroupHistoryEntry = components['schemas']['StudentGroupHistoryEntry'];
export type StudentAttendanceEntry = components['schemas']['StudentAttendanceEntry'];
export type ListStudentsParams = NonNullable<paths['/students']['get']['parameters']['query']>;
export type CreateStudentRequest = components['schemas']['CreateStudentRequest'];
export type UpdateStudentRequest = components['schemas']['UpdateStudentRequest'];
export type DeleteStudentQuery = NonNullable<
  paths['/students/{id}']['delete']['parameters']['query']
>;
export interface DeleteStudentParams {
  id: string;
  reason_id?: string | undefined;
  comment?: string | undefined;
}

export async function listStudentsPage(params?: ListStudentsParams): Promise<StudentListResponse> {
  const { data, response } = await api.GET('/students', {
    params: params ? { query: params } : {},
  });
  if (data === undefined) {
    throw new Error(`students_load_failed:${String(response.status)}`);
  }
  return data;
}

export async function listStudents(params?: ListStudentsParams): Promise<Student[]> {
  const res = await listStudentsPage(params);
  return res.items;
}

const MAX_AUTO_PAGES = 50;

export async function listAllStudents(
  params?: Omit<ListStudentsParams, 'cursor' | 'limit'>,
): Promise<Student[]> {
  const out: Student[] = [];
  let cursor: string | undefined;
  for (let i = 0; i < MAX_AUTO_PAGES; i++) {
    const query: ListStudentsParams = { ...params, limit: 100 };
    if (cursor) query.cursor = cursor;
    const res = await listStudentsPage(query);
    out.push(...res.items);
    if (!res.page.has_more || !res.page.next_cursor) break;
    cursor = res.page.next_cursor;
  }
  return out;
}

export async function getStudent(id: string): Promise<Student> {
  const { data, response } = await api.GET('/students/{id}', {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new Error(`student_load_failed:${String(response.status)}`);
  }
  return data;
}

export async function listStudentGroupHistory(id: string): Promise<StudentGroupHistoryEntry[]> {
  const { data, response } = await api.GET('/students/{id}/group-history', {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new Error(`student_history_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function listStudentAttendance(id: string): Promise<StudentAttendanceEntry[]> {
  const { data, response } = await api.GET('/students/{id}/attendance', {
    params: { path: { id } },
  });
  if (data === undefined) {
    throw new Error(`student_attendance_failed:${String(response.status)}`);
  }
  return data.items;
}

export async function createStudent(body: CreateStudentRequest): Promise<Student> {
  const { data, response } = await api.POST('/students', { body });
  if (data === undefined) {
    throw new Error(`student_create_failed:${String(response.status)}`);
  }
  return data;
}

export async function updateStudent(id: string, body: UpdateStudentRequest): Promise<Student> {
  const { data, response } = await api.PATCH('/students/{id}', {
    params: { path: { id } },
    body,
  });
  if (data === undefined) {
    throw new Error(`student_update_failed:${String(response.status)}`);
  }
  return data;
}

export async function deleteStudent(params: DeleteStudentParams): Promise<void> {
  const query: DeleteStudentQuery = {};
  if (params.reason_id) query.reason_id = params.reason_id;
  if (params.comment) query.comment = params.comment;
  const { response } = await api.DELETE('/students/{id}', {
    params: {
      path: { id: params.id },
      ...(Object.keys(query).length > 0 ? { query } : {}),
    },
  });
  if (!response.ok) {
    throw new Error(`student_delete_failed:${String(response.status)}`);
  }
}
