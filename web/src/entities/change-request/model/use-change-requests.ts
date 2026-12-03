import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  approveChangeRequest,
  createChangeRequest,
  listChangeRequests,
  rejectChangeRequest,
  type ChangeRequestStatus,
  type CreateChangeRequestInput,
} from '../api/change-requests';

export function useChangeRequestsQuery(
  status?: MaybeRefOrGetter<ChangeRequestStatus | undefined>,
  reportId?: MaybeRefOrGetter<string | undefined>,
) {
  return useQuery({
    queryKey: ['change-requests', () => toValue(status) ?? 'all', () => toValue(reportId) ?? 'all'],
    queryFn: () =>
      listChangeRequests({
        status: toValue(status),
        report_id: toValue(reportId),
      }),
  });
}

export function useCreateChangeRequestMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateChangeRequestInput) => createChangeRequest(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['change-requests'] });
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useApproveChangeRequestMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => approveChangeRequest(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['change-requests'] });
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useRejectChangeRequestMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, comment }: { id: string; comment: string }) =>
      rejectChangeRequest(id, comment),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['change-requests'] });
    },
  });
}
