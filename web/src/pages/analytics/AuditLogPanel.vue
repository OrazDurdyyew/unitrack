<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useAuditLogPageQuery,
  type AuditLogEntry,
  type ListAuditLogParams,
} from '@/entities/analytics';
import { formatAshgabatDateTime } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiSelect, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { localizeUserName, localizeAction } = useLocalizer();

const knownEntityTypes = new Set([
  'report',
  'change_request',
  'student',
  'study_group',
  'user',
  'report_type',
  'settings',
]);

const entityType = ref('');
const cursorStack = ref<(string | undefined)[]>([undefined]);
const currentCursor = computed(() => cursorStack.value[cursorStack.value.length - 1]);
const pageNumber = computed(() => cursorStack.value.length);

watch(entityType, () => {
  cursorStack.value = [undefined];
});

const queryParams = computed<ListAuditLogParams>(() => {
  const p: ListAuditLogParams = { limit: 25 };
  if (currentCursor.value) p.cursor = currentCursor.value;
  if (entityType.value) p.entity_type = entityType.value;
  return p;
});

const auditPage = useAuditLogPageQuery(queryParams);
const auditItems = computed(() => auditPage.data.value?.items ?? []);
const hasMore = computed(() => Boolean(auditPage.data.value?.page.has_more));
const nextCursor = computed(() => auditPage.data.value?.page.next_cursor ?? undefined);

const entityOptions = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'report', label: t('common.entityTypes.report') },
  { value: 'change_request', label: t('common.entityTypes.change_request') },
  { value: 'student', label: t('common.entityTypes.student') },
  { value: 'study_group', label: t('common.entityTypes.study_group') },
  { value: 'user', label: t('common.entityTypes.user') },
  { value: 'report_type', label: t('common.entityTypes.report_type') },
  { value: 'settings', label: t('common.entityTypes.settings') },
]);

function formatEntityType(val: string): string {
  return knownEntityTypes.has(val) ? t(`common.entityTypes.${val}`) : val;
}

function formatValues(row: AuditLogEntry): string {
  const parts: string[] = [];
  if (row.old_value) parts.push(`- ${row.old_value}`);
  if (row.new_value) parts.push(`+ ${row.new_value}`);
  return parts.length > 0 ? parts.join(' | ') : '—';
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
</script>

<template>
  <section class="audit-panel">
    <div class="audit-panel__toolbar">
      <UiSelect
        v-model="entityType"
        :label="t('pages.analytics.entityFilterLabel')"
        :options="entityOptions"
      />
    </div>

    <div v-if="auditPage.isPending.value" class="audit-panel__state">
      <UiSpinner />
    </div>
    <div v-else-if="auditPage.isError.value" class="audit-panel__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <UiEmptyState v-else-if="auditItems.length === 0" :title="t('common.empty')" />
    <table v-else class="audit-panel__table">
      <thead>
        <tr>
          <th class="audit-panel__th">{{ t('pages.analytics.colActor') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colAction') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colEntity') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colValues') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colDevice') }}</th>
          <th class="audit-panel__th">{{ t('pages.analytics.colTime') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="row in auditItems" :key="row.id" class="audit-panel__row">
          <td class="audit-panel__td audit-panel__td--strong">
            {{ localizeUserName(row.actor_name) }}
          </td>
          <td class="audit-panel__td">{{ localizeAction(row.action) }}</td>
          <td class="audit-panel__td">{{ formatEntityType(row.entity_type) }}</td>
          <td class="audit-panel__td audit-panel__td--mono">{{ formatValues(row) }}</td>
          <td class="audit-panel__td audit-panel__td--device">{{ row.device_info ?? '—' }}</td>
          <td class="audit-panel__td audit-panel__td--num">
            {{ formatAshgabatDateTime(row.created_at) }}
          </td>
        </tr>
      </tbody>
    </table>

    <footer v-if="pageNumber > 1 || hasMore" class="audit-panel__pagination">
      <UiButton size="sm" variant="ghost" :disabled="pageNumber <= 1" @click="goPrevPage">
        {{ t('common.prevPage') }}
      </UiButton>
      <span class="audit-panel__page-num">{{ t('common.pageNumber', { page: pageNumber }) }}</span>
      <UiButton size="sm" variant="ghost" :disabled="!hasMore" @click="goNextPage">
        {{ t('common.nextPage') }}
      </UiButton>
    </footer>
  </section>
</template>

<style scoped>
.audit-panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.audit-panel__toolbar {
  max-width: 260px;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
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

.audit-panel__td--mono {
  max-width: 280px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: var(--font-size-xs);
  white-space: nowrap;
}

.audit-panel__td--device {
  max-width: 200px;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
  white-space: nowrap;
}

.audit-panel__td--num {
  font-variant-numeric: tabular-nums;
}

.audit-panel__pagination {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: flex-end;
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-line-default);
}

.audit-panel__page-num {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}
</style>
