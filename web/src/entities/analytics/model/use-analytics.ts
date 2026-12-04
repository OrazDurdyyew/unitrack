import { useQuery } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  getTodayAnalytics,
  listAuditLog,
  listAuditLogPage,
  listRiskStudents,
  type ListAuditLogParams,
} from '../api/analytics';

export function useTodayAnalyticsQuery(
  date?: MaybeRefOrGetter<string | undefined>,
  enabled: MaybeRefOrGetter<boolean> = true,
) {
  return useQuery({
    queryKey: ['analytics', 'today', () => toValue(date) ?? ''],
    queryFn: () => getTodayAnalytics(toValue(date)),
    enabled,
  });
}

export function useRiskStudentsQuery(
  dateFrom: MaybeRefOrGetter<string>,
  dateTo: MaybeRefOrGetter<string>,
  minAbsences: MaybeRefOrGetter<number> = 5,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'risk-students',
      () => toValue(dateFrom),
      () => toValue(dateTo),
      () => toValue(minAbsences),
    ],
    queryFn: () =>
      listRiskStudents({
        date_from: toValue(dateFrom),
        date_to: toValue(dateTo),
        min_absences: toValue(minAbsences),
      }),
  });
}

export function useAuditLogPageQuery(params: MaybeRefOrGetter<ListAuditLogParams>) {
  return useQuery({
    queryKey: ['audit', 'log', 'page', () => toValue(params)],
    queryFn: () => listAuditLogPage(toValue(params)),
  });
}

export function useAuditLogQuery() {
  return useQuery({
    queryKey: ['audit', 'log'],
    queryFn: listAuditLog,
  });
}
