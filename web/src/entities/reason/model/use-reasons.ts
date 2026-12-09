import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';

import {
  createAbsenceReason,
  deleteAbsenceReason,
  listAbsenceReasons,
  updateAbsenceReason,
  type CreateAbsenceReasonRequest,
  type UpdateAbsenceReasonRequest,
} from '../api/reasons';

export function useAbsenceReasonsQuery(includeInactive = true) {
  return useQuery({
    queryKey: ['reasons', includeInactive],
    queryFn: () => listAbsenceReasons(includeInactive),
  });
}

export function useCreateAbsenceReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateAbsenceReasonRequest) => createAbsenceReason(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reasons'] });
    },
  });
}

export function useUpdateAbsenceReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, body }: { id: string; body: UpdateAbsenceReasonRequest }) =>
      updateAbsenceReason(id, body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reasons'] });
    },
  });
}

export function useDeleteAbsenceReasonMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteAbsenceReason(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reasons'] });
    },
  });
}
