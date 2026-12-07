<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { exportAnalyticsXLSX, useAnalyticsComparisonQuery } from '@/entities/analytics';
import { useSessionStore } from '@/entities/session';
import { useFacultiesQuery } from '@/entities/structure';
import { todayAshgabatISO } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiSelect, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const props = withDefaults(
  defineProps<{
    includeDrafts?: boolean;
  }>(),
  { includeDrafts: false },
);

const { t } = useI18n();
const session = useSessionStore();
const { localizeFaculty } = useLocalizer();

function thirtyDaysAgoISO(): string {
  const d = new Date();
  d.setDate(d.getDate() - 30);
  return d.toISOString().slice(0, 10);
}

const dateFrom = ref(thirtyDaysAgoISO());
const dateTo = ref(todayAshgabatISO());
const selectedFacultyId = ref('');
const exporting = ref(false);

const faculties = useFacultiesQuery();
const showFacultyFilter = computed(
  () =>
    session.user?.role === 'admin' ||
    session.user?.role === 'rector' ||
    session.user?.role === 'prorector' ||
    session.user?.role === 'rectorate_staff',
);

const facultyOptions = computed(() => [
  { value: '', label: t('pages.analytics.allFaculties') },
  ...(faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.name),
  })),
]);

const comparison = useAnalyticsComparisonQuery(
  dateFrom,
  dateTo,
  () => selectedFacultyId.value || undefined,
  () => props.includeDrafts,
);

function pct(val: number): string {
  return `${val.toFixed(1)}%`;
}

async function onExportXLSX(): Promise<void> {
  exporting.value = true;
  try {
    const params: {
      kind: 'comparison';
      dateFrom: string;
      dateTo: string;
      facultyId?: string;
      includeDrafts?: boolean;
    } = {
      kind: 'comparison',
      dateFrom: dateFrom.value,
      dateTo: dateTo.value,
      includeDrafts: props.includeDrafts,
    };
    if (selectedFacultyId.value) params.facultyId = selectedFacultyId.value;
    await exportAnalyticsXLSX(params);
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <section class="cmp-panel">
    <div class="cmp-panel__toolbar">
      <UiTextField v-model="dateFrom" type="date" :label="t('pages.analytics.dateFrom')" />
      <UiTextField v-model="dateTo" type="date" :label="t('pages.analytics.dateTo')" />
      <UiSelect
        v-if="showFacultyFilter"
        v-model="selectedFacultyId"
        :label="t('pages.groups.facultyFilterLabel')"
        :options="facultyOptions"
      />
      <UiButton variant="ghost" :loading="exporting" @click="onExportXLSX">
        {{ t('pages.analytics.exportExcel') }}
      </UiButton>
    </div>

    <div v-if="comparison.isPending.value" class="cmp-panel__state"><UiSpinner /></div>
    <div v-else-if="comparison.isError.value || !comparison.data.value" class="cmp-panel__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else>
      <div class="cmp-panel__card">
        <h3 class="cmp-panel__title">{{ t('pages.analytics.comparisonFacultiesTitle') }}</h3>
        <UiEmptyState
          v-if="comparison.data.value.by_faculty.length === 0"
          :title="t('common.empty')"
        />
        <table v-else class="cmp-panel__table">
          <thead>
            <tr>
              <th class="cmp-panel__th">{{ t('pages.analytics.colFaculty') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colReports') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colTotalStudents') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colPresent') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colAbsent') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colLate') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colPercent') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in comparison.data.value.by_faculty"
              :key="row.id"
              class="cmp-panel__row"
            >
              <td class="cmp-panel__td cmp-panel__td--strong">
                {{ localizeFaculty(row.name) }}
              </td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.reports_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.total_students }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.present_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.absent_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.late_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num cmp-panel__td--strong">
                {{ pct(row.attendance_percent) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div class="cmp-panel__card">
        <h3 class="cmp-panel__title">{{ t('pages.analytics.comparisonGroupsTitle') }}</h3>
        <UiEmptyState
          v-if="comparison.data.value.by_group.length === 0"
          :title="t('common.empty')"
        />
        <table v-else class="cmp-panel__table">
          <thead>
            <tr>
              <th class="cmp-panel__th">{{ t('pages.analytics.colGroup') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colFaculty') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colReports') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colTotalStudents') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colPresent') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colAbsent') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colLate') }}</th>
              <th class="cmp-panel__th">{{ t('pages.analytics.colPercent') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="row in comparison.data.value.by_group" :key="row.id" class="cmp-panel__row">
              <td class="cmp-panel__td cmp-panel__td--strong">
                <RouterLink class="cmp-panel__link" :to="`/groups/${row.id}`">
                  {{ row.name }}
                </RouterLink>
              </td>
              <td class="cmp-panel__td">
                {{ row.faculty_name ? localizeFaculty(row.faculty_name) : '—' }}
              </td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.reports_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.total_students }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.present_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.absent_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num">{{ row.late_count }}</td>
              <td class="cmp-panel__td cmp-panel__td--num cmp-panel__td--strong">
                {{ pct(row.attendance_percent) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<style scoped>
.cmp-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.cmp-panel__toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: flex-end;
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.cmp-panel__card {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.cmp-panel__title {
  padding: var(--space-3) var(--space-4);
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
  border-bottom: 1px solid var(--color-line-default);
}

.cmp-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.cmp-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.cmp-panel__th {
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

.cmp-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.cmp-panel__row:last-child .cmp-panel__td {
  border-bottom: 0;
}

.cmp-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.cmp-panel__td--num {
  font-variant-numeric: tabular-nums;
}

.cmp-panel__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.cmp-panel__link:hover {
  text-decoration: underline;
}
</style>
