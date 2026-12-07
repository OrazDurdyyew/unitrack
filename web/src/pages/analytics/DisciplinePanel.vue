<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { useAnalyticsDisciplineQuery, type DisciplineItem } from '@/entities/analytics';
import { formatAshgabatDateTime, todayAshgabatISO } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiEmptyState, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const { localizeFaculty, localizeReportType } = useLocalizer();
const date = ref(todayAshgabatISO());
const discipline = useAnalyticsDisciplineQuery(date);

function statusTone(item: DisciplineItem): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (item.status === 'on_time') return 'ok';
  if (item.status === 'late') return 'wait';
  if (item.status === 'missing') return 'danger';
  return 'neutral';
}
</script>

<template>
  <section class="disc-panel">
    <div class="disc-panel__toolbar">
      <UiTextField v-model="date" type="date" :label="t('pages.reports.colDate')" />
      <template v-if="discipline.data.value">
        <UiStatus
          :tone="discipline.data.value.is_working_day ? 'ok' : 'wait'"
          :label="
            discipline.data.value.is_working_day
              ? t('pages.analytics.workingDay')
              : `${t('pages.analytics.nonWorkingDay')}${discipline.data.value.day_title ? ` (${discipline.data.value.day_title})` : ''}`
          "
        />
      </template>
    </div>

    <div v-if="discipline.isPending.value" class="disc-panel__state"><UiSpinner /></div>
    <div v-else-if="discipline.isError.value || !discipline.data.value" class="disc-panel__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else>
      <div class="disc-panel__kpis">
        <article class="disc-panel__kpi">
          <span class="disc-panel__kpi-label">{{ t('pages.analytics.discExpected') }}</span>
          <strong class="disc-panel__kpi-value">{{ discipline.data.value.expected_count }}</strong>
        </article>
        <article class="disc-panel__kpi">
          <span class="disc-panel__kpi-label">{{ t('pages.analytics.discOnTime') }}</span>
          <strong class="disc-panel__kpi-value">{{ discipline.data.value.on_time_count }}</strong>
        </article>
        <article class="disc-panel__kpi">
          <span class="disc-panel__kpi-label">{{ t('pages.analytics.discLate') }}</span>
          <strong class="disc-panel__kpi-value">{{ discipline.data.value.late_count }}</strong>
        </article>
        <article class="disc-panel__kpi">
          <span class="disc-panel__kpi-label">{{ t('pages.analytics.discMissing') }}</span>
          <strong class="disc-panel__kpi-value">{{ discipline.data.value.missing_count }}</strong>
        </article>
        <article class="disc-panel__kpi">
          <span class="disc-panel__kpi-label">{{ t('pages.analytics.discReturned') }}</span>
          <strong class="disc-panel__kpi-value">{{ discipline.data.value.returned_count }}</strong>
        </article>
      </div>

      <div class="disc-panel__card">
        <UiEmptyState v-if="discipline.data.value.items.length === 0" :title="t('common.empty')" />
        <table v-else class="disc-panel__table">
          <thead>
            <tr>
              <th class="disc-panel__th">{{ t('pages.analytics.colGroup') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colFaculty') }}</th>
              <th class="disc-panel__th">{{ t('pages.reports.colType') }}</th>
              <th class="disc-panel__th">{{ t('pages.settings.colDueTime') }}</th>
              <th class="disc-panel__th">{{ t('pages.reports.colStatus') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colReturns') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.submittedAtCol') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in discipline.data.value.items"
              :key="`${item.group_id}-${item.report_type_id}`"
              class="disc-panel__row"
            >
              <td class="disc-panel__td disc-panel__td--strong">
                <RouterLink
                  v-if="item.report_id"
                  class="disc-panel__link"
                  :to="`/reports/${item.report_id}`"
                >
                  {{ item.group_name }}
                </RouterLink>
                <span v-else>{{ item.group_name }}</span>
              </td>
              <td class="disc-panel__td">{{ localizeFaculty(item.faculty_name) }}</td>
              <td class="disc-panel__td">{{ localizeReportType(item.report_type_name) }}</td>
              <td class="disc-panel__td disc-panel__td--num">{{ item.due_time || '—' }}</td>
              <td class="disc-panel__td">
                <UiStatus
                  :tone="statusTone(item)"
                  :label="t(`pages.analytics.discStatus.${item.status}`)"
                />
              </td>
              <td class="disc-panel__td disc-panel__td--num">
                <UiStatus
                  v-if="item.returns_count > 0"
                  tone="wait"
                  :label="String(item.returns_count)"
                />
                <span v-else>{{ '—' }}</span>
              </td>
              <td class="disc-panel__td disc-panel__td--num">
                {{ item.submitted_at ? formatAshgabatDateTime(item.submitted_at) : '—' }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>

      <div v-if="discipline.data.value.returns.length > 0" class="disc-panel__card">
        <h3 class="disc-panel__title">{{ t('pages.analytics.returnsTitle') }}</h3>
        <table class="disc-panel__table">
          <thead>
            <tr>
              <th class="disc-panel__th">{{ t('pages.analytics.colGroup') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colFaculty') }}</th>
              <th class="disc-panel__th">{{ t('pages.reports.colType') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colReturnedBy') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colComment') }}</th>
              <th class="disc-panel__th">{{ t('pages.analytics.colTime') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="(ret, idx) in discipline.data.value.returns"
              :key="`${ret.report_id}-${String(idx)}`"
              class="disc-panel__row"
            >
              <td class="disc-panel__td disc-panel__td--strong">
                <RouterLink class="disc-panel__link" :to="`/reports/${ret.report_id}`">
                  {{ ret.group_name }}
                </RouterLink>
              </td>
              <td class="disc-panel__td">{{ localizeFaculty(ret.faculty_name) }}</td>
              <td class="disc-panel__td">{{ localizeReportType(ret.report_type_name) }}</td>
              <td class="disc-panel__td">{{ ret.actor_name }}</td>
              <td class="disc-panel__td">{{ ret.comment || '—' }}</td>
              <td class="disc-panel__td disc-panel__td--num">
                {{ formatAshgabatDateTime(ret.created_at) }}
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </template>
  </section>
</template>

<style scoped>
.disc-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.disc-panel__toolbar {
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

.disc-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.disc-panel__kpis {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 150px), 1fr));
  gap: var(--space-4);
}

@media (width <= 860px) {
  .disc-panel__kpis {
    grid-template-columns: repeat(2, 1fr);
  }
}

.disc-panel__kpi {
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.disc-panel__kpi-label {
  display: block;
  margin-bottom: var(--space-2);
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.disc-panel__kpi-value {
  font-size: var(--font-size-2xl);
  color: var(--color-ink-900);
  font-variant-numeric: tabular-nums;
}

.disc-panel__card {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.disc-panel__title {
  padding: var(--space-3) var(--space-4);
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
  border-bottom: 1px solid var(--color-line-default);
}

.disc-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.disc-panel__th {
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

.disc-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.disc-panel__row:last-child .disc-panel__td {
  border-bottom: 0;
}

.disc-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.disc-panel__td--num {
  font-variant-numeric: tabular-nums;
}

.disc-panel__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.disc-panel__link:hover {
  text-decoration: underline;
}
</style>
