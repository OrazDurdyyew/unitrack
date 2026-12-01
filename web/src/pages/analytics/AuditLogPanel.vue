<script setup lang="ts">
import { useI18n } from 'vue-i18n';

import { useAuditLogQuery } from '@/entities/analytics';
import { formatAshgabatDateTime } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiEmptyState, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { localizeUserName, localizeAction } = useLocalizer();
const audit = useAuditLogQuery();
</script>

<template>
  <section class="audit-panel">
    <div v-if="audit.isPending.value" class="audit-panel__state">
      <UiSpinner />
    </div>
    <div v-else-if="audit.isError.value" class="audit-panel__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <UiEmptyState
      v-else-if="!audit.data.value || audit.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="audit-panel__table">
      <thead>
        <tr>
          <th class="audit-panel__th">{{ t('pages.analytics.colActor') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colAction') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colEntity') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colTime') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in audit.data.value" :key="row.id" class="audit-panel__row">
          <td class="audit-panel__td audit-panel__td--strong">
            {{ localizeUserName(row.actor_name) }}
          </td>
          <td class="audit-panel__td">{{ localizeAction(row.action) }}</td>
          <td class="audit-panel__td">{{ row.entity_type }}</td>
          <td class="audit-panel__td audit-panel__td--num">
            {{ formatAshgabatDateTime(row.created_at) }}
          </td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.audit-panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.audit-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.audit-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.audit-panel__th {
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

.audit-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.audit-panel__row:last-child .audit-panel__td {
  border-bottom: 0;
}

.audit-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.audit-panel__td--num {
  font-variant-numeric: tabular-nums;
}
</style>
