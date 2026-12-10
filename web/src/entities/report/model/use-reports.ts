import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  approveReport,
  batchApproveReports,
  createReport,
  deleteReport,
  getReport,
  listAllReports,
  listReports,
  listReportsPage,
  listReportTypes,
  returnReport,
  submitReport,
  updateReportItems,
  type CreateReportRequest,
  type ListReportsParams,
  type ReportStatus,
  type UpdateReportItemPatch,
} from '../api/reports';

export function useReportTypesQuery() {
  return useQuery({
    queryKey: ['report-types'],
    queryFn: listReportTypes,
  });
}

export function useReportsPageQuery(
  params: MaybeRefOrGetter<ListReportsParams>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  return useQuery({
    queryKey: ['reports', 'page', () => toValue(params)],
    queryFn: () => listReportsPage(toValue(params)),
    enabled,
  });
}

export function useAllReportsQuery(
  params?: MaybeRefOrGetter<Omit<ListReportsParams, 'cursor' | 'limit'>>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  return useQuery({
    queryKey: ['reports', 'all', () => (params ? toValue(params) : {})],
    queryFn: () => listAllReports(params ? toValue(params) : undefined),
    enabled,
  });
}

export function useReportsQuery(status?: MaybeRefOrGetter<ReportStatus | undefined>) {
  return useQuery({
    queryKey: ['reports', () => toValue(status) ?? 'all'],
    queryFn: () => {
      const st = toValue(status);
      return listReports(st ? { status: st } : undefined);
    },
  });
}

export function useReportDetailQuery(id: MaybeRefOrGetter<string>) {
  return useQuery({
    queryKey: ['reports', 'detail', () => toValue(id)],
    queryFn: () => getReport(toValue(id)),
  });
}

export function useCreateReportMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (body: CreateReportRequest) => createReport(body),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useUpdateReportItemsMutation(id: MaybeRefOrGetter<string>) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (items: UpdateReportItemPatch[]) => updateReportItems(toValue(id), items),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useSubmitReportMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => submitReport(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useApproveReportMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => approveReport(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useReturnReportMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: ({ id, comment }: { id: string; comment: string }) => returnReport(id, comment),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useBatchApproveReportsMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (reportIds: string[]) => batchApproveReports(reportIds),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}

export function useDeleteReportMutation() {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: (id: string) => deleteReport(id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ['reports'] });
    },
  });
}
