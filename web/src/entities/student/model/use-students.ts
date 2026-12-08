import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createStudent,
  deleteStudent,
  getStudent,
  listAllStudents,
  listStudentAttendance,
  listStudentGroupHistory,
  listStudents,
  listStudentsPage,
  updateStudent,
  type CreateStudentRequest,
  type DeleteStudentParams,
  type ListStudentsParams,
  type UpdateStudentRequest,
} from '../api/students';

export function useStudentsPageQuery(params: MaybeRefOrGetter<ListStudentsParams>) {
  return useQuery({
    queryKey: ['students', 'page', () => toValue(params)],
    queryFn: () => listStudentsPage(toValue(params)),
  });
}

export function useAllStudentsQuery(
  params?: MaybeRefOrGetter<Omit<ListStudentsParams, 'cursor' | 'limit'>>,
  enabled?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: ['students', 'all', () => (params ? toValue(params) : {})],
    queryFn: () => listAllStudents(params ? toValue(params) : undefined),
    enabled: () => (enabled === undefined ? true : toValue(enabled)),
  });
}

export function useStudentsQuery(
  groupId?: MaybeRefOrGetter<string | undefined>,
  q?: MaybeRefOrGetter<string | undefined>,
) {
  return useQuery({
    queryKey: ['students', () => toValue(groupId) ?? '', () => toValue(q) ?? ''],
    queryFn: () => {
      const gid = toValue(groupId);
      const search = toValue(q);
      const params: ListStudentsParams = {};
      if (gid) params.group_id = gid;
      if (search) params.q = search;
      return listStudents(params);
    },
  });
}

export function useStudentDetailQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['students', 'detail', () => toValue(id)],
    queryFn: () => getStudent(toValue(id)),
    enabled: () => Boolean(toValue(id)),
  });
}

export function useStudentGroupHistoryQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['students', 'group-history', () => toValue(id)],
    queryFn: () => listStudentGroupHistory(toValue(id)),
    enabled: () => Boolean(toValue(id)),
  });
}

export function useStudentAttendanceQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['students', 'attendance', () => toValue(id)],
    queryFn: () => listStudentAttendance(toValue(id)),
    enabled: () => Boolean(toValue(id)),
  });
}

export function useCreateStudentMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateStudentRequest) => createStudent(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['students'] });
    },
  });
}

export function useUpdateStudentMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateStudentRequest }) =>
      updateStudent(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['students'] });
    },
  });
}

export function useDeleteStudentMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (params: DeleteStudentParams) => deleteStudent(params),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['students'] });
      void qc.invalidateQueries({ queryKey: ['reports'] });
      void qc.invalidateQueries({ queryKey: ['analytics'] });
    },
  });
}
