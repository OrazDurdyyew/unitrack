<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useAbsenceReasonsQuery,
  useUpdateAbsenceReasonMutation,
  type AbsenceReason,
} from '@/entities/reason';
import { CreateReasonDialog } from '@/features/create-reason';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiPageHeader, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeReason } = useLocalizer();
const createOpen = ref(false);
const reasons = useAbsenceReasonsQuery(true);
const updateMut = useUpdateAbsenceReasonMutation();

function toggleActive(r: AbsenceReason): void {
  updateMut.mutate({ id: r.id, body: { is_active: !r.is_active } });
}
</script>

<template>
  <main class="reasons-page">
    <UiPageHeader :title="t('pages.reasons.title')" :subtitle="t('pages.reasons.subtitle')">
      <template #actions>
        <UiButton v-if="can('reasons:write')" @click="createOpen = true">
          {{ t('pages.reasons.createButton') }}
        </UiButton>
      </template>
    </UiPageHeader>
    <CreateReasonDialog v-model:open="createOpen" />

    <section class="reasons-page__panel">
      <div v-if="reasons.isPending.value" class="reasons-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="reasons.isError.value" class="reasons-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!reasons.data.value || reasons.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="reasons-page__table">
        <thead>
          <tr>
            <th class="reasons-page__th">{{ t('pages.reasons.colName') }}</th>
            <th class="reasons-page__th">{{ t('pages.reasons.colDocument') }}</th>
            <th class="reasons-page__th">{{ t('pages.reasons.colComment') }}</th>
            <th class="reasons-page__th">{{ t('pages.reasons.colCounts') }}</th>
            <th class="reasons-page__th">{{ t('pages.reasons.colStatus') }}</th>
            <th v-if="can('reasons:write')" class="reasons-page__th">
              {{ t('pages.reasons.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in reasons.data.value" :key="r.id" class="reasons-page__row">
            <td class="reasons-page__td reasons-page__td--strong">
              {{ localizeReason(r.code || r.name) }}
            </td>
            <td class="reasons-page__td">
              {{ r.requires_document ? t('common.yes') : t('common.no') }}
            </td>
            <td class="reasons-page__td">
              {{ r.requires_comment ? t('common.yes') : t('common.no') }}
            </td>
            <td class="reasons-page__td">
              {{ r.counts_as_absence ? t('common.yes') : t('common.no') }}
            </td>
            <td class="reasons-page__td">
              <UiStatus
                :tone="r.is_active ? 'ok' : 'neutral'"
                :label="r.is_active ? t('common.active') : t('common.inactive')"
              />
            </td>
            <td v-if="can('reasons:write')" class="reasons-page__td">
              <UiButton
                size="sm"
                :variant="r.is_active ? 'danger' : 'ghost'"
                :loading="updateMut.isPending.value"
                @click="toggleActive(r)"
              >
                {{ r.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
              </UiButton>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.reasons-page {
  max-width: 1120px;
}

.reasons-page__panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.reasons-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.reasons-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.reasons-page__th {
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

.reasons-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.reasons-page__row:last-child .reasons-page__td {
  border-bottom: 0;
}

.reasons-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}
</style>
