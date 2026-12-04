import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createStudent,
  listStudents,
  listStudentsPage,
  updateStudent,
  type CreateStudentRequest,
  type ListStudentsParams,
  type UpdateStudentRequest,
} from '../api/students';

export function useStudentsPageQuery(params: MaybeRefOrGetter<ListStudentsParams>) {
  return useQuery({
    queryKey: ['students', 'page', () => toValue(params)],
    queryFn: () => listStudentsPage(toValue(params)),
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
