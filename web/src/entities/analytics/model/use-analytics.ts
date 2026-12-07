import { useQuery } from '@tanstack/vue-query';
import { toValue, type MaybeRefOrGetter } from 'vue';

import {
  getAnalyticsComparison,
  getAnalyticsDiscipline,
  getAnalyticsDynamics,
  getAnalyticsReasons,
  getTodayAnalytics,
  listAbsentToday,
  listAuditLog,
  listAuditLogPage,
  listRiskStudents,
  type ListAuditLogParams,
} from '../api/analytics';

export function useTodayAnalyticsQuery(
  date?: MaybeRefOrGetter<string | undefined>,
  enabled: MaybeRefOrGetter<boolean> = true,
  includeDrafts?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'today',
      () => toValue(date) ?? '',
      () => Boolean(toValue(includeDrafts)),
    ],
    queryFn: () => getTodayAnalytics(toValue(date), Boolean(toValue(includeDrafts))),
    enabled,
  });
}

export function useAbsentTodayQuery(
  date?: MaybeRefOrGetter<string | undefined>,
  facultyId?: MaybeRefOrGetter<string | undefined>,
  groupId?: MaybeRefOrGetter<string | undefined>,
  includeDrafts?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'absent-today',
      () => toValue(date) ?? '',
      () => toValue(facultyId) ?? '',
      () => toValue(groupId) ?? '',
      () => Boolean(toValue(includeDrafts)),
    ],
    queryFn: () => {
      const params: {
        date?: string;
        facultyId?: string;
        groupId?: string;
        includeDrafts?: boolean;
      } = {
        includeDrafts: Boolean(toValue(includeDrafts)),
      };
      const d = toValue(date);
      const fid = toValue(facultyId);
      const gid = toValue(groupId);
      if (d) params.date = d;
      if (fid) params.facultyId = fid;
      if (gid) params.groupId = gid;
      return listAbsentToday(params);
    },
  });
}

export function useAnalyticsComparisonQuery(
  dateFrom: MaybeRefOrGetter<string>,
  dateTo: MaybeRefOrGetter<string>,
  facultyId?: MaybeRefOrGetter<string | undefined>,
  includeDrafts?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'comparison',
      () => toValue(dateFrom),
      () => toValue(dateTo),
      () => toValue(facultyId) ?? '',
      () => Boolean(toValue(includeDrafts)),
    ],
    queryFn: () => {
      const params: {
        dateFrom: string;
        dateTo: string;
        facultyId?: string;
        includeDrafts?: boolean;
      } = {
        dateFrom: toValue(dateFrom),
        dateTo: toValue(dateTo),
        includeDrafts: Boolean(toValue(includeDrafts)),
      };
      const fid = toValue(facultyId);
      if (fid) params.facultyId = fid;
      return getAnalyticsComparison(params);
    },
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

export function useAnalyticsDynamicsQuery(
  dateFrom: MaybeRefOrGetter<string>,
  dateTo: MaybeRefOrGetter<string>,
  includeDrafts?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'dynamics',
      () => toValue(dateFrom),
      () => toValue(dateTo),
      () => Boolean(toValue(includeDrafts)),
    ],
    queryFn: () =>
      getAnalyticsDynamics(toValue(dateFrom), toValue(dateTo), Boolean(toValue(includeDrafts))),
  });
}

export function useAnalyticsReasonsQuery(
  dateFrom: MaybeRefOrGetter<string>,
  dateTo: MaybeRefOrGetter<string>,
  includeDrafts?: MaybeRefOrGetter<boolean>,
) {
  return useQuery({
    queryKey: [
      'analytics',
      'reasons',
      () => toValue(dateFrom),
      () => toValue(dateTo),
      () => Boolean(toValue(includeDrafts)),
    ],
    queryFn: () =>
      getAnalyticsReasons(toValue(dateFrom), toValue(dateTo), Boolean(toValue(includeDrafts))),
  });
}

export function useAnalyticsDisciplineQuery(date?: MaybeRefOrGetter<string | undefined>) {
  return useQuery({
    queryKey: ['analytics', 'discipline', () => toValue(date) ?? ''],
    queryFn: () => getAnalyticsDiscipline(toValue(date)),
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
