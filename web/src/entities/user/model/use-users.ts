import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  changeUserPassword,
  createUser,
  handoverUser,
  listUsers,
  updateUser,
  type CreateUserRequest,
  type HandoverUserRequest,
  type UpdateUserRequest,
} from '../api/users';

export function useUsersQuery(
  q?: MaybeRefOrGetter<string | undefined>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  return useQuery({
    queryKey: ['users', () => toValue(q) ?? ''],
    queryFn: () => {
      const search = toValue(q);
      return listUsers(search ? { q: search } : undefined);
    },
    enabled,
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

export function useHandoverUserMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: HandoverUserRequest }) => handoverUser(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['users'] });
      void qc.invalidateQueries({ queryKey: ['study-groups'] });
    },
  });
}

export function useChangeUserPasswordMutation() {
  return useMutation({
    mutationFn: ({
      id,
      newPassword,
      mustChangePassword,
      currentPassword,
    }: {
      id: string;
      newPassword: string;
      mustChangePassword?: boolean;
      currentPassword?: string;
    }) => changeUserPassword(id, newPassword, mustChangePassword, currentPassword),
  });
}
