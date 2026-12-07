<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  exportAnalyticsXLSX,
  useAnalyticsDynamicsQuery,
  useAnalyticsReasonsQuery,
} from '@/entities/analytics';
import { formatAshgabatDate, todayAshgabatISO } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const props = withDefaults(
  defineProps<{
    includeDrafts?: boolean;
  }>(),
  { includeDrafts: false },
);

const { t } = useI18n();
const { localizeReason } = useLocalizer();

function thirtyDaysAgoISO(): string {
  const d = new Date();
  d.setDate(d.getDate() - 30);
  return d.toISOString().slice(0, 10);
}

const dateFrom = ref(thirtyDaysAgoISO());
const dateTo = ref(todayAshgabatISO());
const exporting = ref(false);

const dynamics = useAnalyticsDynamicsQuery(dateFrom, dateTo, () => props.includeDrafts);
const reasons = useAnalyticsReasonsQuery(dateFrom, dateTo, () => props.includeDrafts);

async function onExportXLSX(): Promise<void> {
  exporting.value = true;
  try {
    await exportAnalyticsXLSX({
      kind: 'dynamics',
      dateFrom: dateFrom.value,
      dateTo: dateTo.value,
      includeDrafts: props.includeDrafts,
    });
  } finally {
    exporting.value = false;
  }
}

function pct(val: number): string {
  return `${val.toFixed(1)}%`;
}
</script>

<template>
  <section class="dyn-panel">
    <div class="dyn-panel__toolbar">
      <UiTextField v-model="dateFrom" type="date" :label="t('pages.analytics.dateFrom')" />
      <UiTextField v-model="dateTo" type="date" :label="t('pages.analytics.dateTo')" />
      <UiButton variant="ghost" :loading="exporting" @click="onExportXLSX">
        {{ t('pages.analytics.exportExcel') }}
      </UiButton>
    </div>

    <div class="dyn-panel__card">
      <h3 class="dyn-panel__title">{{ t('pages.analytics.dynamicsTitle') }}</h3>
      <div v-if="dynamics.isPending.value" class="dyn-panel__state"><UiSpinner /></div>
      <div v-else-if="dynamics.isError.value" class="dyn-panel__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!dynamics.data.value || dynamics.data.value.length === 0"
        :title="t('common.empty')"
      />
      <div v-else class="dyn-panel__bars">
        <div v-for="pt in dynamics.data.value" :key="pt.date" class="dyn-panel__bar-row">
          <span class="dyn-panel__bar-date">{{ formatAshgabatDate(pt.date) }}</span>
          <div class="dyn-panel__bar-track">
            <div
              class="dyn-panel__bar-fill"
              :style="{ width: `${Math.min(100, Math.max(0, pt.attendance_percent))}%` }"
            />
          </div>
          <span class="dyn-panel__bar-val">
            {{ pct(pt.attendance_percent) }} ({{ pt.present_count }}/{{ pt.total_students
            }}<template v-if="pt.late_count > 0">
              · {{ t('pages.analytics.colLate') }}: {{ pt.late_count }}</template
            >)
          </span>
        </div>
      </div>
    </div>

    <div class="dyn-panel__card">
      <h3 class="dyn-panel__title">{{ t('pages.analytics.topReasonsTitle') }}</h3>
      <div v-if="reasons.isPending.value" class="dyn-panel__state"><UiSpinner /></div>
      <div v-else-if="reasons.isError.value" class="dyn-panel__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!reasons.data.value || reasons.data.value.items.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="dyn-panel__table">
        <thead>
          <tr>
            <th class="dyn-panel__th">{{ t('pages.reportDetail.reasonLabel') }}</th>
            <th class="dyn-panel__th">{{ t('pages.analytics.colCount') }}</th>
            <th class="dyn-panel__th">{{ t('pages.analytics.colDocumented') }}</th>
            <th class="dyn-panel__th">{{ t('pages.analytics.colPercent') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in reasons.data.value.items" :key="item.reason_id" class="dyn-panel__row">
            <td class="dyn-panel__td dyn-panel__td--strong">
              {{ localizeReason(item.code || item.name) }}
            </td>
            <td class="dyn-panel__td dyn-panel__td--num">{{ item.count }}</td>
            <td class="dyn-panel__td dyn-panel__td--num">{{ item.documented_count }}</td>
            <td class="dyn-panel__td dyn-panel__td--num">{{ pct(item.percent) }}</td>
          </tr>
        </tbody>
      </table>
    </div>

    <div
      v-if="reasons.data.value && reasons.data.value.other_comments.length > 0"
      class="dyn-panel__card"
    >
      <h3 class="dyn-panel__title">{{ t('pages.analytics.otherCommentsTitle') }}</h3>
      <table class="dyn-panel__table">
        <thead>
          <tr>
            <th class="dyn-panel__th">{{ t('pages.reports.colDate') }}</th>
            <th class="dyn-panel__th">{{ t('pages.analytics.colStudent') }}</th>
            <th class="dyn-panel__th">{{ t('pages.analytics.colGroup') }}</th>
            <th class="dyn-panel__th">{{ t('pages.reportDetail.commentLabel') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(c, idx) in reasons.data.value.other_comments"
            :key="idx"
            class="dyn-panel__row"
          >
            <td class="dyn-panel__td dyn-panel__td--num">
              {{ formatAshgabatDate(c.report_date) }}
            </td>
            <td class="dyn-panel__td dyn-panel__td--strong">{{ c.student_name }}</td>
            <td class="dyn-panel__td">{{ c.group_name }}</td>
            <td class="dyn-panel__td">{{ c.comment }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.dyn-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.dyn-panel__toolbar {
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

.dyn-panel__card {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.dyn-panel__title {
  padding: var(--space-3) var(--space-4);
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
  border-bottom: 1px solid var(--color-line-default);
}

.dyn-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.dyn-panel__bars {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  padding: var(--space-4);
}

.dyn-panel__bar-row {
  display: grid;
  grid-template-columns: 96px 1fr 130px;
  gap: var(--space-3);
  align-items: center;
}

.dyn-panel__bar-date {
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
  font-variant-numeric: tabular-nums;
}

.dyn-panel__bar-track {
  height: 10px;
  overflow: hidden;
  background: var(--color-bg-default);
  border-radius: var(--radius-full);
}

.dyn-panel__bar-fill {
  height: 100%;
  background: var(--color-green-600);
  border-radius: var(--radius-full);
}

.dyn-panel__bar-val {
  font-size: var(--font-size-sm);
  color: var(--color-ink-900);
  text-align: right;
  font-variant-numeric: tabular-nums;
}

.dyn-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.dyn-panel__th {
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

.dyn-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.dyn-panel__row:last-child .dyn-panel__td {
  border-bottom: 0;
}

.dyn-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.dyn-panel__td--num {
  font-variant-numeric: tabular-nums;
}

@media (width <= 640px) {
  .dyn-panel__bar-row {
    grid-template-columns: 84px 1fr;
  }

  .dyn-panel__bar-val {
    grid-column: 1 / -1;
    text-align: left;
  }
}
</style>
