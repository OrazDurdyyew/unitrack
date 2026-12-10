<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import {
  useBatchApproveReportsMutation,
  useDeleteReportMutation,
  useReportsPageQuery,
  useReportTypesQuery,
  type ListReportsParams,
  type ReportStatus,
  type ReportSummary,
} from '@/entities/report';
import { useSessionStore } from '@/entities/session';
import { useFacultiesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { CreateReportDialog } from '@/features/create-report';
import { useAccess } from '@/shared/lib/access';
import { formatAshgabatDate } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiDialog,
  UiEmptyState,
  UiPageHeader,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const { can } = useAccess();
const session = useSessionStore();
const { localizeFaculty, localizeReportType, localizeUserName } = useLocalizer();

function queryDate(raw: unknown): string {
  return typeof raw === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(raw.trim()) ? raw.trim() : '';
}

const selectedStatus = ref<ReportStatus | undefined>(undefined);
const selectedFacultyId = ref('');
const selectedGroupId = ref('');
const selectedReportTypeId = ref('');
const dateFrom = ref(queryDate(route.query.date_from));
const dateTo = ref(queryDate(route.query.date_to));
const cursorStack = ref<(string | undefined)[]>([undefined]);
const currentCursor = computed(() => cursorStack.value[cursorStack.value.length - 1]);
const pageNumber = computed(() => cursorStack.value.length);

const createOpen = ref(false);
const selectedIds = ref<string[]>([]);
const batchResult = ref<{ approved: number; skipped: number } | null>(null);
const deleteDialogOpen = ref(false);
const deletingReport = ref<ReportSummary | null>(null);
const deleteError = ref('');

const canPickFaculty = computed(() => !session.user?.faculty_id);
const effectiveFacultyId = computed<string | undefined>(() => {
  if (selectedFacultyId.value) return selectedFacultyId.value;
  return session.user?.faculty_id ?? undefined;
});

const faculties = useFacultiesQuery();
const groups = useStudyGroupsQuery(effectiveFacultyId);
const reportTypes = useReportTypesQuery();

watch(selectedFacultyId, () => {
  selectedGroupId.value = '';
});

watch(
  [selectedStatus, selectedFacultyId, selectedGroupId, selectedReportTypeId, dateFrom, dateTo],
  () => {
    cursorStack.value = [undefined];
  },
);

const queryParams = computed<ListReportsParams>(() => {
  const p: ListReportsParams = { limit: 25 };
  if (currentCursor.value) p.cursor = currentCursor.value;
  if (selectedStatus.value) p.status = selectedStatus.value;
  if (canPickFaculty.value && selectedFacultyId.value) p.faculty_id = selectedFacultyId.value;
  if (selectedGroupId.value) p.group_id = selectedGroupId.value;
  if (selectedReportTypeId.value) p.report_type_id = selectedReportTypeId.value;
  if (dateFrom.value && /^\d{4}-\d{2}-\d{2}$/.test(dateFrom.value.trim())) {
    p.date_from = dateFrom.value.trim();
  }
  if (dateTo.value && /^\d{4}-\d{2}-\d{2}$/.test(dateTo.value.trim())) {
    p.date_to = dateTo.value.trim();
  }
  return p;
});

const reportsPage = useReportsPageQuery(queryParams);
const reportItems = computed(() => reportsPage.data.value?.items ?? []);
const hasMore = computed(() => Boolean(reportsPage.data.value?.page.has_more));
const nextCursor = computed(() => reportsPage.data.value?.page.next_cursor ?? undefined);

const batchApproveMut = useBatchApproveReportsMutation();
const deleteMut = useDeleteReportMutation();

function openReport(id: string): void {
  void router.push(`/reports/${id}`);
}

function canDeleteDraft(r: ReportSummary): boolean {
  return (
    (r.status === 'draft' || r.status === 'returned') &&
    (r.author_id === session.user?.id || can('structure:write'))
  );
}

function openDeleteDraft(r: ReportSummary): void {
  deleteError.value = '';
  deletingReport.value = r;
  deleteDialogOpen.value = true;
}

function onConfirmDeleteDraft(): void {
  if (!deletingReport.value) return;
  deleteMut.mutate(deletingReport.value.id, {
    onSuccess: () => {
      deletingReport.value = null;
      deleteDialogOpen.value = false;
    },
    onError: () => {
      deleteDialogOpen.value = false;
      deleteError.value = t('common.loadError');
    },
  });
}

const facultyOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
]);

const groupOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(groups.data.value ?? []).map((g) => ({ value: g.id, label: g.name })),
]);

const reportTypeOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(reportTypes.data.value ?? []).map((rt) => ({
    value: rt.id,
    label: localizeReportType(rt.name),
  })),
]);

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
    onSuccess: (res) => {
      selectedIds.value = [];
      batchResult.value = {
        approved: res.approved_ids.length,
        skipped: res.skipped_ids.length,
      };
    },
  });
}

function goNextPage(): void {
  if (hasMore.value && nextCursor.value) {
    cursorStack.value = [...cursorStack.value, nextCursor.value];
  }
}

function goPrevPage(): void {
  if (cursorStack.value.length > 1) {
    cursorStack.value = cursorStack.value.slice(0, -1);
  }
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

      <div class="reports-page__controls">
        <UiSelect
          v-if="canPickFaculty"
          v-model="selectedFacultyId"
          :label="t('pages.reports.facultyFilter')"
          :options="facultyOptions"
        />
        <UiSelect
          v-model="selectedGroupId"
          :label="t('pages.reports.groupFilter')"
          :options="groupOptions"
        />
        <UiSelect
          v-model="selectedReportTypeId"
          :label="t('pages.reports.typeFilter')"
          :options="reportTypeOptions"
        />
        <UiTextField
          v-model="dateFrom"
          placeholder="YYYY-MM-DD"
          :label="t('pages.reports.dateFromFilter')"
        />
        <UiTextField
          v-model="dateTo"
          placeholder="YYYY-MM-DD"
          :label="t('pages.reports.dateToFilter')"
        />
      </div>

      <div v-if="batchResult" class="reports-page__notice">
        <UiStatus
          :tone="batchResult.skipped > 0 ? 'wait' : 'ok'"
          :label="
            batchResult.skipped > 0
              ? t('pages.reports.batchApproveNoticeWithSkipped', batchResult)
              : t('pages.reports.batchApproveNotice', batchResult)
          "
        />
      </div>

      <div v-if="deleteError" class="reports-page__notice">
        <UiStatus tone="danger" :label="deleteError" />
      </div>

      <div v-if="reportsPage.isPending.value" class="reports-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="reportsPage.isError.value" class="reports-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState v-else-if="reportItems.length === 0" :title="t('common.empty')" />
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
            <th class="reports-page__th">{{ t('pages.reports.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="r in reportItems"
            :key="r.id"
            class="reports-page__row"
            @click="openReport(r.id)"
          >
            <td v-if="canBatchApprove" class="reports-page__td" @click.stop>
              <input
                v-if="canApproveRow(r)"
                type="checkbox"
                :checked="selectedIds.includes(r.id)"
                @change="toggleSelect(r.id)"
              />
            </td>
            <td class="reports-page__td">
              <RouterLink class="reports-page__link" :to="`/reports/${r.id}`" @click.stop>
                {{ r.group_name }}
              </RouterLink>
            </td>
            <td class="reports-page__td">{{ localizeReportType(r.report_type_name) }}</td>
            <td class="reports-page__td reports-page__td--num">
              {{ formatAshgabatDate(r.report_date) }}
            </td>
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
            <td class="reports-page__td" @click.stop>
              <div class="reports-page__actions">
                <UiButton size="sm" variant="ghost" @click="openReport(r.id)">
                  {{ t('pages.reports.openButton') }}
                </UiButton>
                <UiButton
                  v-if="canDeleteDraft(r)"
                  size="sm"
                  variant="danger"
                  @click="openDeleteDraft(r)"
                >
                  {{ t('common.delete') }}
                </UiButton>
              </div>
            </td>
          </tr>
        </tbody>
      </table>

      <footer v-if="pageNumber > 1 || hasMore" class="reports-page__pagination">
        <UiButton size="sm" variant="ghost" :disabled="pageNumber <= 1" @click="goPrevPage">
          {{ t('common.prevPage') }}
        </UiButton>
        <span class="reports-page__page-num">{{
          t('common.pageNumber', { page: pageNumber })
        }}</span>
        <UiButton size="sm" variant="ghost" :disabled="!hasMore" @click="goNextPage">
          {{ t('common.nextPage') }}
        </UiButton>
      </footer>
    </section>

    <UiDialog v-model:open="deleteDialogOpen" :title="t('pages.reports.deleteDraftTitle')">
      <p v-if="deletingReport" class="reports-page__confirm">
        {{ t('pages.reports.deleteDraftConfirm', { group: deletingReport.group_name }) }}
      </p>
      <template #footer>
        <UiButton variant="ghost" @click="deleteDialogOpen = false">
          {{ t('common.cancel') }}
        </UiButton>
        <UiButton
          variant="danger"
          :loading="deleteMut.isPending.value"
          @click="onConfirmDeleteDraft"
        >
          {{ t('common.delete') }}
        </UiButton>
      </template>
    </UiDialog>
  </main>
</template>

<style scoped>
.reports-page {
  max-width: 1180px;
}

.reports-page__panel {
  overflow-x: auto;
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

.reports-page__controls {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 170px), 1fr));
  gap: var(--space-3);
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.reports-page__notice {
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

.reports-page__row {
  cursor: pointer;
}

.reports-page__row:hover {
  background: var(--color-bg-default);
}

.reports-page__row:last-child .reports-page__td {
  border-bottom: 0;
}

.reports-page__td--num {
  font-variant-numeric: tabular-nums;
}

.reports-page__link {
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.reports-page__link:hover {
  text-decoration: underline;
}

.reports-page__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.reports-page__confirm {
  margin: 0;
  font-size: var(--font-size-md);
  color: var(--color-ink-700);
}

.reports-page__pagination {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: flex-end;
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-line-default);
}

.reports-page__page-num {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}
</style>
