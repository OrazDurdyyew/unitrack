import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  createUser,
  listUsers,
  updateUser,
  type CreateUserRequest,
  type UpdateUserRequest,
} from '../api/users';

export function useUsersQuery(q?: MaybeRefOrGetter<string | undefined>) {
  return useQuery({
    queryKey: ['users', () => toValue(q) ?? ''],
    queryFn: () => {
      const search = toValue(q);
      return listUsers(search ? { q: search } : undefined);
    },
  });
}

export function useCreateUserMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateUserRequest) => createUser(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['users'] });
    },
  });
}

export function useUpdateUserMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateUserRequest }) => updateUser(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['users'] });
    },
  });
}
