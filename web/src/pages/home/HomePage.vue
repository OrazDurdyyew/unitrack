<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { useTodayAnalyticsQuery } from '@/entities/analytics';
import { useReportsPageQuery, type ReportStatus } from '@/entities/report';
import { useSessionStore } from '@/entities/session';
import { useHealthQuery } from '@/entities/system';
import { CreateReportDialog } from '@/features/create-report';
import { useAccess } from '@/shared/lib/access';
import { formatAshgabatDate } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiPageHeader, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeReportType } = useLocalizer();
const session = useSessionStore();
const health = useHealthQuery();
const summary = useTodayAnalyticsQuery(undefined, () => can('analytics:read'));
const reportsPage = useReportsPageQuery({ limit: 12 }, () => can('reports:read'));
const createOpen = ref(false);

const subtitle = computed(() => {
  if (!session.user) return t('pages.home.subtitle');
  return t('pages.home.welcome', { name: session.user.full_name });
});

const queueItems = computed(() => {
  const list = reportsPage.data.value?.items ?? [];
  const pending = list.filter(
    (r) => r.status === 'at_dean' || r.status === 'at_rectorate' || r.status === 'returned',
  );
  return (pending.length > 0 ? pending : list).slice(0, 6);
});

function formatPct(value: number): string {
  return `${value.toFixed(1)}%`;
}

function statusTone(status: ReportStatus): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (status === 'approved') return 'ok';
  if (status === 'at_dean' || status === 'at_rectorate') return 'wait';
  if (status === 'returned') return 'danger';
  return 'neutral';
}
</script>

<template>
  <main class="home-page">
    <UiPageHeader :title="t('pages.home.title')" :subtitle="subtitle">
      <template #actions>
        <UiButton v-if="can('reports:create')" @click="createOpen = true">
          {{ t('pages.reports.createButton') }}
        </UiButton>
        <UiSpinner v-if="health.isPending.value" />
        <UiStatus
          v-else-if="health.isError.value"
          tone="danger"
          :label="t('pages.home.serverDown')"
        />
        <UiStatus
          v-else-if="health.data.value"
          tone="ok"
          :label="t('pages.home.serverOk', { version: health.data.value.version })"
        />
      </template>
    </UiPageHeader>
    <CreateReportDialog v-model:open="createOpen" />

    <section v-if="can('analytics:read') && summary.data.value" class="home-page__kpis">
      <article class="home-page__kpi">
        <span class="home-page__kpi-label">{{ t('pages.analytics.kpiAttendance') }}</span>
        <strong class="home-page__kpi-value">
          {{ formatPct(summary.data.value.attendance_percent) }}
        </strong>
      </article>
      <article class="home-page__kpi">
        <span class="home-page__kpi-label">{{ t('pages.analytics.kpiAbsent') }}</span>
        <strong class="home-page__kpi-value">{{ summary.data.value.absent_count }}</strong>
      </article>
      <article class="home-page__kpi">
        <span class="home-page__kpi-label">{{ t('pages.analytics.kpiLate') }}</span>
        <strong class="home-page__kpi-value">{{ summary.data.value.late_count }}</strong>
      </article>
      <article class="home-page__kpi">
        <span class="home-page__kpi-label">{{ t('pages.analytics.kpiPending') }}</span>
        <strong class="home-page__kpi-value">
          {{ summary.data.value.pending_approval_count }}
        </strong>
      </article>
      <article class="home-page__kpi">
        <span class="home-page__kpi-label">{{ t('pages.analytics.kpiMissing') }}</span>
        <strong class="home-page__kpi-value">
          {{ summary.data.value.missing_reports_count }}
        </strong>
      </article>
    </section>

    <section v-if="can('reports:read')" class="home-page__panel">
      <div class="home-page__panel-head">
        <h2 class="home-page__panel-title">{{ t('pages.home.queueTitle') }}</h2>
        <div class="home-page__links">
          <RouterLink class="home-page__link" to="/reports">
            {{ t('pages.home.openAllReports') }}
          </RouterLink>
          <RouterLink class="home-page__link" to="/dormitory-check">
            {{ t('pages.home.openDormitoryCheck') }}
          </RouterLink>
          <RouterLink v-if="can('analytics:read')" class="home-page__link" to="/analytics">
            {{ t('pages.home.openAnalytics') }}
          </RouterLink>
        </div>
      </div>

      <div v-if="reportsPage.isPending.value" class="home-page__state">
        <UiSpinner />
      </div>
      <UiEmptyState v-else-if="queueItems.length === 0" :title="t('common.empty')" />
      <div v-else class="home-page__list">
        <RouterLink
          v-for="r in queueItems"
          :key="r.id"
          class="home-page__row"
          :to="`/reports/${r.id}`"
        >
          <div class="home-page__row-main">
            <strong class="home-page__row-group">{{ r.group_name }}</strong>
            <span class="home-page__row-meta">
              {{ localizeReportType(r.report_type_name) }} · {{ formatAshgabatDate(r.report_date) }}
            </span>
          </div>
          <div class="home-page__row-side">
            <span class="home-page__row-num">{{ r.present_count }}/{{ r.total_count }}</span>
            <UiStatus
              :tone="statusTone(r.status)"
              :label="t(`common.reportStatuses.${r.status}`)"
            />
          </div>
        </RouterLink>
      </div>
    </section>
  </main>
</template>

<style scoped>
.home-page {
  max-width: 1120px;
}

.home-page__kpis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: var(--space-4);
  margin-bottom: var(--space-5);
}

.home-page__kpi {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-4) var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.home-page__kpi-label {
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

.home-page__kpi-value {
  font-size: var(--font-size-2xl);
  font-weight: 600;
  color: var(--color-ink-900);
  font-variant-numeric: tabular-nums;
}

.home-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.home-page__panel-head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.home-page__panel-title {
  margin: 0;
  font-size: var(--font-size-lg);
  color: var(--color-ink-900);
}

.home-page__links {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-4);
}

.home-page__link {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.home-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.home-page__row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  color: inherit;
  text-decoration: none;
  border-bottom: 1px solid var(--color-line-default);
}

.home-page__row:last-child {
  border-bottom: 0;
}

.home-page__row:hover {
  background: var(--color-bg-default);
}

.home-page__row-main {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.home-page__row-group {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
}

.home-page__row-meta {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.home-page__row-side {
  display: flex;
  gap: var(--space-3);
  align-items: center;
}

.home-page__row-num {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

@media (width <= 900px) {
  .home-page__kpis {
    grid-template-columns: repeat(2, 1fr);
  }
}

@media (width <= 480px) {
  .home-page__kpis {
    grid-template-columns: 1fr;
  }
}
</style>
