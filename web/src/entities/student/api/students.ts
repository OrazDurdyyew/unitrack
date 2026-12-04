import { api, type components, type paths } from '@/shared/api';

export type Student = components['schemas']['Student'];
export type StudentStatus = components['schemas']['StudentStatus'];
export type StudentListResponse = components['schemas']['StudentListResponse'];
export type ListStudentsParams = NonNullable<paths['/students']['get']['parameters']['query']>;
export type CreateStudentRequest = components['schemas']['CreateStudentRequest'];
export type UpdateStudentRequest = components['schemas']['UpdateStudentRequest'];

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
