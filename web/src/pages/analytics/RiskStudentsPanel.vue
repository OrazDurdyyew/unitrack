<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useRiskStudentsQuery } from '@/entities/analytics';
import { todayAshgabatISO } from '@/shared/lib/date';
import { buildCSV, downloadCSV } from '@/shared/lib/export';
import { UiButton, UiEmptyState, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();

function thirtyDaysAgoISO(): string {
  const d = new Date();
  d.setDate(d.getDate() - 30);
  return d.toISOString().slice(0, 10);
}

const dateFrom = ref(thirtyDaysAgoISO());
const dateTo = ref(todayAshgabatISO());
const minAbsencesText = ref('3');
const minAbsences = computed(() => {
  const n = Number(minAbsencesText.value);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 1;
});

const risk = useRiskStudentsQuery(dateFrom, dateTo, minAbsences);

function onExportCSV(): void {
  const rows = risk.data.value;
  if (!rows) return;
  const csv = buildCSV(
    [
      t('pages.analytics.colStudent'),
      t('pages.analytics.colGroup'),
      t('pages.analytics.colTotalAbsences'),
      t('pages.analytics.colUndocumented'),
    ],
    rows.map((r) => [r.full_name, r.group_name, r.absences_total, r.absences_undocumented]),
  );
  downloadCSV(`unitrack-risk-students-${dateFrom.value}-${dateTo.value}.csv`, csv);
}
</script>

<template>
  <section class="risk-panel">
    <div class="risk-panel__toolbar">
      <UiTextField v-model="dateFrom" :label="t('pages.analytics.dateFrom')" />
      <UiTextField v-model="dateTo" :label="t('pages.analytics.dateTo')" />
      <UiTextField v-model="minAbsencesText" :label="t('pages.analytics.minAbsences')" />
      <UiButton v-if="risk.data.value?.length" variant="ghost" @click="onExportCSV">
        {{ t('common.exportCsv') }}
      </UiButton>
    </div>

    <div v-if="risk.isPending.value" class="risk-panel__state">
      <UiSpinner />
    </div>
    <div v-else-if="risk.isError.value" class="risk-panel__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <UiEmptyState
      v-else-if="!risk.data.value || risk.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="risk-panel__table">
      <thead>
        <tr>
          <th class="risk-panel__th">{{ t('pages.analytics.colStudent') }}</th>
          <th class="risk-panel__th">{{ t('pages.analytics.colGroup') }}</th>
          <th class="risk-panel__th">{{ t('pages.analytics.colTotalAbsences') }}</th>
          <th class="risk-panel__th">{{ t('pages.analytics.colUndocumented') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in risk.data.value" :key="row.student_id" class="risk-panel__row">
          <td class="risk-panel__td risk-panel__td--strong">{{ row.full_name }}</td>
          <td class="risk-panel__td">{{ row.group_name }}</td>
          <td class="risk-panel__td risk-panel__td--num">{{ row.absences_total }}</td>
          <td class="risk-panel__td risk-panel__td--num">{{ row.absences_undocumented }}</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.risk-panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.risk-panel__toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: flex-end;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.risk-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.risk-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.risk-panel__th {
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

.risk-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.risk-panel__row:last-child .risk-panel__td {
  border-bottom: 0;
}

.risk-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.risk-panel__td--num {
  font-variant-numeric: tabular-nums;
}
</style>
