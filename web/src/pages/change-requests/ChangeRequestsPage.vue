<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import {
  useApproveChangeRequestMutation,
  useChangeRequestsQuery,
  useRejectChangeRequestMutation,
  type ChangeRequestItem,
  type ChangeRequestStatus,
} from '@/entities/change-request';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiDialog,
  UiEmptyState,
  UiPageHeader,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeReason, localizeUserName } = useLocalizer();

const selectedStatus = ref<ChangeRequestStatus | undefined>(undefined);
const statusFilters: readonly (ChangeRequestStatus | undefined)[] = [
  undefined,
  'pending',
  'approved',
  'rejected',
];

const requests = useChangeRequestsQuery(selectedStatus);
const approveMut = useApproveChangeRequestMutation();
const rejectMut = useRejectChangeRequestMutation();

const rejectOpen = ref(false);
const rejectId = ref<string | null>(null);
const rejectComment = ref('');

function statusTone(status: ChangeRequestStatus): 'ok' | 'wait' | 'danger' {
  if (status === 'approved') return 'ok';
  if (status === 'rejected') return 'danger';
  return 'wait';
}

function canApprove(stage: 'dean' | 'rectorate'): boolean {
  return stage === 'dean'
    ? can('change_requests:resolve_dean')
    : can('change_requests:resolve_rectorate');
}

function openReject(id: string): void {
  rejectId.value = id;
  rejectComment.value = '';
  rejectOpen.value = true;
}

function onRejectSubmit(): void {
  if (!rejectId.value || rejectComment.value.trim().length < 3) return;
  rejectMut.mutate(
    { id: rejectId.value, comment: rejectComment.value.trim() },
    {
      onSuccess: () => {
        rejectOpen.value = false;
        rejectId.value = null;
        rejectComment.value = '';
      },
    },
  );
}

function formatChangeSummary(ch: ChangeRequestItem): string {
  const parts = [ch.student_name || ch.student_id];
  if (ch.state === 'present') {
    parts.push(t('pages.reportDetail.present'));
  } else {
    parts.push(ch.reason_name ? localizeReason(ch.reason_name) : t('pages.reportDetail.absent'));
  }
  if (ch.comment) parts.push(ch.comment);
  if (ch.document_provided) parts.push(t('pages.reportDetail.documentBadge'));
  return parts.join(' · ');
}
</script>

<template>
  <main class="cr-page">
    <UiPageHeader
      :title="t('pages.changeRequests.title')"
      :subtitle="t('pages.changeRequests.subtitle')"
    />

    <UiDialog v-model:open="rejectOpen" :title="t('pages.changeRequests.rejectTitle')">
      <form @submit.prevent="onRejectSubmit">
        <UiTextField
          v-model="rejectComment"
          :label="t('pages.changeRequests.rejectCommentLabel')"
          :placeholder="t('pages.changeRequests.rejectCommentPlaceholder')"
        />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="rejectOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          variant="danger"
          :loading="rejectMut.isPending.value"
          :disabled="rejectComment.trim().length < 3"
          @click="onRejectSubmit"
        >
          {{ t('pages.changeRequests.reject') }}
        </UiButton>
      </template>
    </UiDialog>

    <section class="cr-page__panel">
      <div class="cr-page__filters">
        <button
          v-for="st in statusFilters"
          :key="st ?? 'all'"
          type="button"
          class="cr-page__chip"
          :class="{ 'cr-page__chip--active': selectedStatus === st }"
          @click="selectedStatus = st"
        >
          {{ st ? t(`common.changeRequestStatuses.${st}`) : t('common.all') }}
        </button>
      </div>

      <div v-if="requests.isPending.value" class="cr-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="requests.isError.value" class="cr-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!requests.data.value || requests.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="cr-page__table">
        <thead>
          <tr>
            <th class="cr-page__th">{{ t('pages.changeRequests.colAuthor') }}</th>
            <th class="cr-page__th">{{ t('pages.changeRequests.colReason') }}</th>
            <th class="cr-page__th">{{ t('pages.changeRequests.colChanges') }}</th>
            <th class="cr-page__th">{{ t('pages.changeRequests.colStatus') }}</th>
            <th class="cr-page__th">{{ t('pages.changeRequests.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="cr in requests.data.value" :key="cr.id" class="cr-page__row">
            <td class="cr-page__td cr-page__td--strong">
              <div>{{ localizeUserName(cr.author_name) }}</div>
              <RouterLink
                class="cr-page__report-link"
                :to="{ name: 'report-detail', params: { id: cr.report_id } }"
              >
                {{ t('pages.changeRequests.openReport') }}
              </RouterLink>
            </td>
            <td class="cr-page__td">
              <div>{{ cr.reason }}</div>
              <div v-if="cr.decision_comment" class="cr-page__resolution">
                {{ cr.decision_comment }}
              </div>
            </td>
            <td class="cr-page__td">
              <ul v-if="cr.changes && cr.changes.length > 0" class="cr-page__changes">
                <li
                  v-for="(ch, idx) in cr.changes"
                  :key="`${cr.id}-${String(idx)}`"
                  class="cr-page__change-item"
                >
                  {{ formatChangeSummary(ch) }}
                </li>
              </ul>
              <span v-else class="cr-page__td--num">{{ cr.changes_count }}</span>
            </td>
            <td class="cr-page__td">
              <UiStatus
                :tone="statusTone(cr.status)"
                :label="t(`common.changeRequestStatuses.${cr.status}`)"
              />
            </td>
            <td class="cr-page__td">
              <div
                v-if="cr.status === 'pending' && canApprove(cr.target_stage)"
                class="cr-page__actions"
              >
                <UiButton
                  size="sm"
                  :loading="approveMut.isPending.value"
                  @click="approveMut.mutate(cr.id)"
                >
                  {{ t('pages.changeRequests.approve') }}
                </UiButton>
                <UiButton size="sm" variant="danger" @click="openReject(cr.id)">
                  {{ t('pages.changeRequests.reject') }}
                </UiButton>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.cr-page {
  max-width: 1120px;
}

.cr-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.cr-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.cr-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.cr-page__th {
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

.cr-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.cr-page__row:last-child .cr-page__td {
  border-bottom: 0;
}

.cr-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.cr-page__filters {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.cr-page__chip {
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 500;
  color: var(--color-ink-500);
  cursor: pointer;
  background: transparent;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-full);
}

.cr-page__chip--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.cr-page__resolution {
  margin-top: var(--space-1);
  font-size: var(--font-size-xs);
  color: var(--color-red-700);
}

.cr-page__actions {
  display: flex;
  gap: var(--space-2);
}

.cr-page__td--num {
  font-variant-numeric: tabular-nums;
}

.cr-page__report-link {
  display: inline-block;
  margin-top: var(--space-1);
  font-size: var(--font-size-xs);
  font-weight: 500;
  color: var(--color-green-700);
  text-decoration: none;
}

.cr-page__changes {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding-left: var(--space-4);
  margin: 0;
  font-size: var(--font-size-xs);
}
</style>
