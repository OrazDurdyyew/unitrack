<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { exportAnalyticsXLSX, useTodayAnalyticsQuery } from '@/entities/analytics';
import { useAccess } from '@/shared/lib/access';
import { buildCSV, downloadCSV } from '@/shared/lib/export';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiCheckbox, UiEmptyState, UiPageHeader, UiSpinner, UiStatus } from '@/shared/ui';

import AbsentTodayPanel from './AbsentTodayPanel.vue';
import AuditLogPanel from './AuditLogPanel.vue';
import ComparisonPanel from './ComparisonPanel.vue';
import DisciplinePanel from './DisciplinePanel.vue';
import DynamicsReasonsPanel from './DynamicsReasonsPanel.vue';
import RiskStudentsPanel from './RiskStudentsPanel.vue';

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty } = useLocalizer();
const activeTab = ref<
  'today' | 'absentToday' | 'comparison' | 'discipline' | 'dynamics' | 'risk' | 'audit'
>('today');
const includeDrafts = ref(false);
const summary = useTodayAnalyticsQuery(undefined, true, includeDrafts);
const exporting = ref(false);

function formatPct(value: number): string {
  return `${value.toFixed(1)}%`;
}

function onExportCSV(): void {
  const data = summary.data.value;
  if (!data) return;
  const csv = buildCSV(
    [
      t('pages.analytics.colFaculty'),
      t('pages.analytics.colPresent'),
      t('pages.analytics.colAbsent'),
      t('pages.analytics.colLate'),
      t('pages.analytics.colPercent'),
      t('pages.analytics.colReports'),
    ],
    data.by_faculty.map((r) => [
      localizeFaculty(r.faculty_name),
      r.present_count,
      r.absent_count,
      r.late_count,
      formatPct(r.attendance_percent),
      `${String(r.reports_approved)}/${String(r.reports_expected)}`,
    ]),
  );
  downloadCSV(`unitrack-summary-${data.date}.csv`, csv);
}

async function onExportXLSX(): Promise<void> {
  const data = summary.data.value;
  if (!data) return;
  exporting.value = true;
  try {
    await exportAnalyticsXLSX({
      kind: 'today',
      dateTo: data.date,
      includeDrafts: includeDrafts.value,
    });
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <main class="analytics-page">
    <UiPageHeader :title="t('pages.analytics.title')" :subtitle="t('pages.analytics.subtitle')">
      <template #actions>
        <template v-if="activeTab === 'today' && summary.data.value">
          <UiButton variant="ghost" :loading="exporting" @click="onExportXLSX">
            {{ t('pages.analytics.exportExcel') }}
          </UiButton>
          <UiButton variant="ghost" @click="onExportCSV">
            {{ t('common.exportCsv') }}
          </UiButton>
        </template>
      </template>
    </UiPageHeader>

    <div class="analytics-page__bar">
      <div class="analytics-page__tabs">
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'today' }"
          @click="activeTab = 'today'"
        >
          {{ t('pages.analytics.tabToday') }}
        </button>
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'absentToday' }"
          @click="activeTab = 'absentToday'"
        >
          {{ t('pages.analytics.tabAbsentToday') }}
        </button>
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'comparison' }"
          @click="activeTab = 'comparison'"
        >
          {{ t('pages.analytics.tabComparison') }}
        </button>
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'discipline' }"
          @click="activeTab = 'discipline'"
        >
          {{ t('pages.analytics.tabDiscipline') }}
        </button>
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'dynamics' }"
          @click="activeTab = 'dynamics'"
        >
          {{ t('pages.analytics.tabDynamics') }}
        </button>
        <button
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'risk' }"
          @click="activeTab = 'risk'"
        >
          {{ t('pages.analytics.tabRisk') }}
        </button>
        <button
          v-if="can('audit:read')"
          type="button"
          class="analytics-page__tab"
          :class="{ 'analytics-page__tab--active': activeTab === 'audit' }"
          @click="activeTab = 'audit'"
        >
          {{ t('pages.analytics.tabAudit') }}
        </button>
      </div>

      <UiCheckbox
        v-if="
          activeTab === 'today' ||
          activeTab === 'absentToday' ||
          activeTab === 'comparison' ||
          activeTab === 'dynamics'
        "
        v-model="includeDrafts"
        :label="t('pages.analytics.includeDraftsToggle')"
      />
    </div>

    <AbsentTodayPanel v-if="activeTab === 'absentToday'" :include-drafts="includeDrafts" />
    <ComparisonPanel v-else-if="activeTab === 'comparison'" :include-drafts="includeDrafts" />
    <DisciplinePanel v-else-if="activeTab === 'discipline'" />
    <DynamicsReasonsPanel v-else-if="activeTab === 'dynamics'" :include-drafts="includeDrafts" />
    <RiskStudentsPanel v-else-if="activeTab === 'risk'" />
    <AuditLogPanel v-else-if="activeTab === 'audit'" />
    <template v-else>
      <div v-if="summary.isPending.value" class="analytics-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="summary.isError.value || !summary.data.value" class="analytics-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <template v-else>
        <div class="analytics-page__notice">
          <UiStatus
            :tone="summary.data.value.is_working_day ? 'ok' : 'wait'"
            :label="
              summary.data.value.is_working_day
                ? t('pages.analytics.workingDay')
                : t('pages.analytics.nonWorkingDay')
            "
          />
          <UiStatus
            v-if="summary.data.value.is_preliminary"
            tone="wait"
            :label="t('pages.analytics.preliminary')"
          />
        </div>

        <section class="analytics-page__kpis">
          <article class="analytics-page__kpi">
            <span class="analytics-page__kpi-label">{{ t('pages.analytics.kpiAttendance') }}</span>
            <strong class="analytics-page__kpi-value">
              {{ formatPct(summary.data.value.attendance_percent) }}
            </strong>
          </article>
          <article class="analytics-page__kpi">
            <span class="analytics-page__kpi-label">{{ t('pages.analytics.kpiAbsent') }}</span>
            <strong class="analytics-page__kpi-value">{{ summary.data.value.absent_count }}</strong>
          </article>
          <article class="analytics-page__kpi">
            <span class="analytics-page__kpi-label">{{ t('pages.analytics.kpiLate') }}</span>
            <strong class="analytics-page__kpi-value">{{ summary.data.value.late_count }}</strong>
          </article>
          <article class="analytics-page__kpi">
            <span class="analytics-page__kpi-label">{{ t('pages.analytics.kpiPending') }}</span>
            <strong class="analytics-page__kpi-value">
              {{ summary.data.value.pending_approval_count }}
            </strong>
          </article>
          <article class="analytics-page__kpi">
            <span class="analytics-page__kpi-label">{{ t('pages.analytics.kpiMissing') }}</span>
            <strong class="analytics-page__kpi-value">
              {{ summary.data.value.missing_reports_count }}
            </strong>
          </article>
        </section>

        <section class="analytics-page__panel">
          <UiEmptyState
            v-if="summary.data.value.by_faculty.length === 0"
            :title="t('common.empty')"
          />
          <table v-else class="analytics-page__table">
            <thead>
              <tr>
                <th class="analytics-page__th">{{ t('pages.analytics.colFaculty') }}</th>
                <th class="analytics-page__th">{{ t('pages.analytics.colPresent') }}</th>
                <th class="analytics-page__th">{{ t('pages.analytics.colAbsent') }}</th>
                <th class="analytics-page__th">{{ t('pages.analytics.colLate') }}</th>
                <th class="analytics-page__th">{{ t('pages.analytics.colPercent') }}</th>
                <th class="analytics-page__th">{{ t('pages.analytics.colReports') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr
                v-for="row in summary.data.value.by_faculty"
                :key="row.faculty_id"
                class="analytics-page__row"
              >
                <td class="analytics-page__td analytics-page__td--strong">
                  {{ localizeFaculty(row.faculty_name) }}
                </td>
                <td class="analytics-page__td analytics-page__td--num">
                  {{ row.present_count }}
                </td>
                <td class="analytics-page__td analytics-page__td--num">{{ row.absent_count }}</td>
                <td class="analytics-page__td analytics-page__td--num">{{ row.late_count }}</td>
                <td class="analytics-page__td analytics-page__td--num">
                  {{ formatPct(row.attendance_percent) }}
                </td>
                <td class="analytics-page__td analytics-page__td--num">
                  {{ row.reports_approved }}/{{ row.reports_expected }}
                </td>
              </tr>
            </tbody>
          </table>
        </section>
      </template>
    </template>
  </main>
</template>

<style scoped>
.analytics-page {
  max-width: 1180px;
}

.analytics-page__bar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  margin-bottom: var(--space-4);
}

.analytics-page__tabs {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.analytics-page__tab {
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 500;
  color: var(--color-ink-500);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-full);
}

.analytics-page__tab--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.analytics-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.analytics-page__notice {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-4);
}

.analytics-page__kpis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: var(--space-4);
  margin-bottom: var(--space-5);
}

@media (width <= 900px) {
  .analytics-page__kpis {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (width <= 480px) {
  .analytics-page__kpis {
    grid-template-columns: 1fr;
  }
}

.analytics-page__kpi {
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.analytics-page__kpi-label {
  display: block;
  margin-bottom: var(--space-2);
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.analytics-page__kpi-value {
  font-size: var(--font-size-2xl);
  color: var(--color-ink-900);
  font-variant-numeric: tabular-nums;
}

.analytics-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.analytics-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.analytics-page__th {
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

.analytics-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.analytics-page__row:last-child .analytics-page__td {
  border-bottom: 0;
}

.analytics-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.analytics-page__td--num {
  font-variant-numeric: tabular-nums;
}
</style>
