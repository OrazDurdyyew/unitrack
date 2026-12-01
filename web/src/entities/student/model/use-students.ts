import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createStudent,
  listStudents,
  updateStudent,
  type CreateStudentRequest,
  type UpdateStudentRequest,
} from '../api/students';

export function useStudentsQuery(
  groupId?: MaybeRefOrGetter<string | undefined>,
  q?: MaybeRefOrGetter<string | undefined>,
) {
  return useQuery({
    queryKey: ['students', () => toValue(groupId) ?? '', () => toValue(q) ?? ''],
    queryFn: () => {
      const gid = toValue(groupId);
      const search = toValue(q);
      const params: { group_id?: string; q?: string } = {};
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
