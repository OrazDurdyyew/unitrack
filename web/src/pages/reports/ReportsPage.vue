<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import {
  useBatchApproveReportsMutation,
  useReportsQuery,
  type ReportStatus,
  type ReportSummary,
} from '@/entities/report';
import { CreateReportDialog } from '@/features/create-report';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiPageHeader, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeReportType, localizeUserName } = useLocalizer();
const selectedStatus = ref<ReportStatus | undefined>(undefined);
const createOpen = ref(false);
const selectedIds = ref<string[]>([]);
const reports = useReportsQuery(selectedStatus);
const batchApproveMut = useBatchApproveReportsMutation();

const canBatchApprove = computed(
  () => can('reports:approve_dean') || can('reports:approve_rectorate'),
);

function canApproveRow(r: ReportSummary): boolean {
  return (
    (r.status === 'at_dean' && can('reports:approve_dean')) ||
    (r.status === 'at_rectorate' && can('reports:approve_rectorate'))
  );
}

function toggleSelect(id: string): void {
  if (selectedIds.value.includes(id)) {
    selectedIds.value = selectedIds.value.filter((x) => x !== id);
  } else {
    selectedIds.value = [...selectedIds.value, id];
  }
}

function onBatchApprove(): void {
  if (selectedIds.value.length === 0) return;
  batchApproveMut.mutate(selectedIds.value, {
    onSuccess: () => {
      selectedIds.value = [];
    },
  });
}

const statusFilters: readonly (ReportStatus | undefined)[] = [
  undefined,
  'draft',
  'at_dean',
  'at_rectorate',
  'approved',
  'returned',
];

function statusTone(status: ReportStatus): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (status === 'approved') return 'ok';
  if (status === 'at_dean' || status === 'at_rectorate') return 'wait';
  if (status === 'returned') return 'danger';
  return 'neutral';
}

function attendancePercent(present: number, total: number): string {
  if (total === 0) return '0%';
  return `${String(Math.round((present * 100) / total))}%`;
}
</script>

<template>
  <main class="reports-page">
    <UiPageHeader :title="t('pages.reports.title')" :subtitle="t('pages.reports.subtitle')">
      <template #actions>
        <UiButton
          v-if="canBatchApprove && selectedIds.length > 0"
          variant="ghost"
          :loading="batchApproveMut.isPending.value"
          @click="onBatchApprove"
        >
          {{ t('pages.reports.batchApprove', { count: selectedIds.length }) }}
        </UiButton>
        <UiButton v-if="can('reports:create')" @click="createOpen = true">
          {{ t('pages.reports.createButton') }}
        </UiButton>
      </template>
    </UiPageHeader>
    <CreateReportDialog v-model:open="createOpen" />

    <section class="reports-page__panel">
      <div class="reports-page__filters">
        <button
          v-for="st in statusFilters"
          :key="st ?? 'all'"
          type="button"
          class="reports-page__chip"
          :class="{ 'reports-page__chip--active': selectedStatus === st }"
          @click="selectedStatus = st"
        >
          {{ st ? t(`common.reportStatuses.${st}`) : t('common.all') }}
        </button>
      </div>

      <div v-if="reports.isPending.value" class="reports-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="reports.isError.value" class="reports-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!reports.data.value || reports.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="reports-page__table">
        <thead>
          <tr>
            <th v-if="canBatchApprove" class="reports-page__th" />
            <th class="reports-page__th">{{ t('pages.reports.colGroup') }}</th>
            <th class="reports-page__th">{{ t('pages.reports.colType') }}</th>
            <th class="reports-page__th">{{ t('pages.reports.colDate') }}</th>
            <th class="reports-page__th">{{ t('pages.reports.colAttendance') }}</th>
            <th class="reports-page__th">{{ t('pages.reports.colAuthor') }}</th>
            <th class="reports-page__th">{{ t('pages.reports.colStatus') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in reports.data.value" :key="r.id" class="reports-page__row">
            <td v-if="canBatchApprove" class="reports-page__td">
              <input
                v-if="canApproveRow(r)"
                type="checkbox"
                :checked="selectedIds.includes(r.id)"
                @change="toggleSelect(r.id)"
              />
            </td>
            <td class="reports-page__td">
              <RouterLink class="reports-page__link" :to="`/reports/${r.id}`">
                {{ r.group_name }}
              </RouterLink>
            </td>
            <td class="reports-page__td">{{ localizeReportType(r.report_type_name) }}</td>
            <td class="reports-page__td reports-page__td--num">{{ r.report_date }}</td>
            <td class="reports-page__td reports-page__td--num">
              {{ attendancePercent(r.present_count, r.total_count) }}
              ({{ r.present_count }}/{{ r.total_count }})
            </td>
            <td class="reports-page__td">{{ localizeUserName(r.author_name) }}</td>
            <td class="reports-page__td">
              <UiStatus
                :tone="statusTone(r.status)"
                :label="t(`common.reportStatuses.${r.status}`)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.reports-page {
  max-width: 1180px;
}

.reports-page__panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.reports-page__filters {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.reports-page__chip {
  height: 32px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.reports-page__chip--active {
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.reports-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.reports-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.reports-page__th {
  padding: var(--space-3) var(--space-4);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.reports-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.reports-page__row:last-child .reports-page__td {
  border-bottom: 0;
}

.reports-page__td--num {
  font-variant-numeric: tabular-nums;
}

.reports-page__link {
  font-weight: 600;
  color: var(--color-ink-900);
  text-decoration: none;
}

.reports-page__link:hover {
  color: var(--color-green-700);
}
</style>
