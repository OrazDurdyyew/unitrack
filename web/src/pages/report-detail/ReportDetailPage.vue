<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import { useChangeRequestsQuery } from '@/entities/change-request';
import {
  useApproveReportMutation,
  useDeleteReportMutation,
  useReportDetailQuery,
  useReturnReportMutation,
  useSubmitReportMutation,
  useUpdateReportItemsMutation,
  type ReportHistoryDiffItem,
  type ReportItem,
  type UpdateReportItemPatch,
} from '@/entities/report';
import { useSessionStore } from '@/entities/session';
import { CreateChangeRequestDialog } from '@/features/create-change-request';
import { MarkAbsenceDialog } from '@/features/mark-absence';
import { useAccess } from '@/shared/lib/access';
import { formatAshgabatDateTime } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiPageHeader, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const { can } = useAccess();
const { localizeReason, localizeReportType, localizeUserName, localizeAction } = useLocalizer();

const reportId = computed(() => String(route.params.id ?? ''));
const detail = useReportDetailQuery(reportId);
const changeRequests = useChangeRequestsQuery(undefined, reportId);
const updateItems = useUpdateReportItemsMutation(reportId);
const submitMut = useSubmitReportMutation();
const approveMut = useApproveReportMutation();
const returnMut = useReturnReportMutation();
const deleteMut = useDeleteReportMutation();

const returnComment = ref('');
const showReturnForm = ref(false);
const absenceOpen = ref(false);
const activeItem = ref<ReportItem | null>(null);
const changeRequestOpen = ref(false);
const deleteDialogOpen = ref(false);
const actionError = ref('');
const pendingAbsentIds = ref<Set<string>>(new Set());

watch(reportId, () => {
  pendingAbsentIds.value = new Set();
  actionError.value = '';
  showReturnForm.value = false;
  deleteDialogOpen.value = false;
});

const isAuthor = computed(() => detail.data.value?.report.author_id === session.user?.id);
const canManageDraft = computed(() => isAuthor.value || can('structure:write'));
const isDraftOrReturned = computed(() => {
  const st = detail.data.value?.report.status;
  return st === 'draft' || st === 'returned';
});
const hasUnmarked = computed(() => (detail.data.value?.report.unmarked_count ?? 0) > 0);
const sortedItems = computed(() => {
  const items = detail.data.value?.items ?? [];
  return [...items].sort((a, b) => {
    if (a.state === 'unmarked' && b.state !== 'unmarked') return -1;
    if (a.state !== 'unmarked' && b.state === 'unmarked') return 1;
    return 0;
  });
});

const canEditDirectly = computed(() => {
  const st = detail.data.value?.report.status;
  if (!st) return false;
  if (st === 'draft' || st === 'returned') {
    return (can('reports:create') && canManageDraft.value) || can('structure:write');
  }
  if (st === 'at_dean') return can('reports:approve_dean');
  if (st === 'at_rectorate') return can('reports:approve_rectorate');
  return false;
});

const canRequestChange = computed(() => {
  const st = detail.data.value?.report.status;
  return Boolean(st) && st !== 'draft' && st !== 'returned' && can('change_requests:create');
});

function isStudentChecked(item: ReportItem): boolean {
  return item.state === 'present' && !pendingAbsentIds.value.has(item.student_id);
}

const totalStudents = computed(() => sortedItems.value.length);
const checkedCount = computed(
  () => sortedItems.value.filter((item) => isStudentChecked(item)).length,
);
const allChecked = computed(
  () => totalStudents.value > 0 && checkedCount.value === totalStudents.value,
);
const someChecked = computed(
  () => checkedCount.value > 0 && checkedCount.value < totalStudents.value,
);
const pendingAbsentCount = computed(
  () => sortedItems.value.filter((item) => pendingAbsentIds.value.has(item.student_id)).length,
);

function onToggleAll(): void {
  if (!canEditDirectly.value || updateItems.isPending.value) return;
  actionError.value = '';
  if (!allChecked.value) {
    pendingAbsentIds.value = new Set();
    const patches: UpdateReportItemPatch[] = sortedItems.value
      .filter((item) => item.state !== 'present')
      .map((item) => ({
        student_id: item.student_id,
        state: 'present',
        reason_id: null,
        comment: null,
        document_provided: false,
      }));
    if (patches.length > 0) {
      updateItems.mutate(patches, {
        onError: () => {
          actionError.value = t('common.loadError');
        },
      });
    }
    return;
  }
  pendingAbsentIds.value = new Set(sortedItems.value.map((item) => item.student_id));
}

function onToggleStudent(item: ReportItem): void {
  if (!canEditDirectly.value || updateItems.isPending.value) return;
  actionError.value = '';
  const next = new Set(pendingAbsentIds.value);
  if (isStudentChecked(item)) {
    next.add(item.student_id);
    pendingAbsentIds.value = next;
    return;
  }
  next.delete(item.student_id);
  pendingAbsentIds.value = next;
  if (item.state !== 'present') {
    markPresent(item.student_id);
  }
}

function markPresent(studentId: string): void {
  if (!canEditDirectly.value) return;
  actionError.value = '';
  const next = new Set(pendingAbsentIds.value);
  next.delete(studentId);
  pendingAbsentIds.value = next;
  updateItems.mutate(
    [
      {
        student_id: studentId,
        state: 'present',
        reason_id: null,
        comment: null,
        document_provided: false,
      },
    ],
    {
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function openAbsenceDialog(item: ReportItem): void {
  if (!canEditDirectly.value) return;
  actionError.value = '';
  activeItem.value = item;
  absenceOpen.value = true;
}

function onSaveAbsence(patch: UpdateReportItemPatch): void {
  updateItems.mutate([patch], {
    onSuccess: () => {
      const next = new Set(pendingAbsentIds.value);
      next.delete(patch.student_id);
      pendingAbsentIds.value = next;
      absenceOpen.value = false;
      activeItem.value = null;
    },
    onError: () => {
      actionError.value = t('common.loadError');
    },
  });
}

function onSubmitDraft(): void {
  actionError.value = '';
  submitMut.mutate(reportId.value, {
    onError: () => {
      actionError.value = t('common.loadError');
    },
  });
}

function onApproveReport(): void {
  actionError.value = '';
  approveMut.mutate(reportId.value, {
    onError: () => {
      actionError.value = t('common.loadError');
    },
  });
}

function onConfirmDeleteDraft(): void {
  actionError.value = '';
  deleteMut.mutate(reportId.value, {
    onSuccess: () => {
      deleteDialogOpen.value = false;
      void router.replace('/reports');
    },
    onError: () => {
      deleteDialogOpen.value = false;
      actionError.value = t('common.loadError');
    },
  });
}

function onReturnSubmit(): void {
  if (returnComment.value.trim().length < 3) return;
  actionError.value = '';
  returnMut.mutate(
    { id: reportId.value, comment: returnComment.value.trim() },
    {
      onSuccess: () => {
        returnComment.value = '';
        showReturnForm.value = false;
      },
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function formatDiffValue(field: string, value: string | null | undefined): string {
  if (!value) return t('pages.reportDetail.diffEmpty');
  if (field === 'state') {
    if (value === 'present') return t('pages.reportDetail.present');
    if (value === 'absent') return t('pages.reportDetail.absent');
    if (value === 'unmarked') return t('pages.reportDetail.unmarked');
  }
  if (field === 'document_provided') {
    return value === 'true' ? t('common.yes') : t('common.no');
  }
  if (field === 'reason') return localizeReason(value);
  return value;
}

function formatDiffLine(d: ReportHistoryDiffItem): string {
  const fieldLabel = t(`pages.reportDetail.diffFields.${d.field}`, d.field);
  return t('pages.reportDetail.diffLine', {
    student: d.student_name,
    field: fieldLabel,
    oldVal: formatDiffValue(d.field, d.old_value),
    newVal: formatDiffValue(d.field, d.new_value),
  });
}
</script>

<template>
  <main class="report-detail">
    <div class="report-detail__back">
      <RouterLink class="report-detail__back-link" to="/reports">
        {{ t('common.back') }}
      </RouterLink>
    </div>

    <div v-if="detail.isPending.value" class="report-detail__state">
      <UiSpinner />
    </div>
    <div v-else-if="detail.isError.value || !detail.data.value" class="report-detail__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else>
      <UiPageHeader
        :title="`${detail.data.value.report.group_name} — ${localizeReportType(detail.data.value.report.report_type_name)}`"
        :subtitle="
          t('pages.reportDetail.stats', {
            present: detail.data.value.report.present_count,
            absent: detail.data.value.report.absent_count,
            total: detail.data.value.report.total_count,
          })
        "
      >
        <template #actions>
          <UiButton
            v-if="
              isDraftOrReturned &&
              (can('reports:submit') || can('structure:write')) &&
              canManageDraft
            "
            :loading="submitMut.isPending.value"
            :disabled="hasUnmarked || pendingAbsentCount > 0"
            @click="onSubmitDraft"
          >
            {{
              can('reports:approve_rectorate')
                ? t('pages.reportDetail.approve')
                : t('pages.reportDetail.submit')
            }}
          </UiButton>
          <UiButton
            v-if="isDraftOrReturned && canManageDraft"
            variant="danger"
            :loading="deleteMut.isPending.value"
            @click="deleteDialogOpen = true"
          >
            {{ t('pages.reportDetail.deleteDraftButton') }}
          </UiButton>
          <UiButton
            v-if="
              (detail.data.value.report.status === 'at_dean' && can('reports:approve_dean')) ||
              (detail.data.value.report.status === 'at_rectorate' &&
                can('reports:approve_rectorate'))
            "
            :loading="approveMut.isPending.value"
            :disabled="hasUnmarked || pendingAbsentCount > 0"
            @click="onApproveReport"
          >
            {{ t('pages.reportDetail.approve') }}
          </UiButton>
          <UiButton
            v-if="
              (detail.data.value.report.status === 'at_dean' && can('reports:approve_dean')) ||
              (detail.data.value.report.status === 'at_rectorate' &&
                can('reports:approve_rectorate'))
            "
            variant="danger"
            @click="showReturnForm = !showReturnForm"
          >
            {{ t('pages.reportDetail.return') }}
          </UiButton>
          <UiButton v-if="canRequestChange" variant="ghost" @click="changeRequestOpen = true">
            {{ t('pages.reportDetail.requestChange') }}
          </UiButton>
        </template>
      </UiPageHeader>

      <MarkAbsenceDialog
        v-model:open="absenceOpen"
        :item="activeItem"
        :loading="updateItems.isPending.value"
        @save="onSaveAbsence"
      />
      <CreateChangeRequestDialog
        v-model:open="changeRequestOpen"
        :report-id="reportId"
        :items="detail.data.value.items"
      />
      <UiDialog v-model:open="deleteDialogOpen" :title="t('pages.reports.deleteDraftTitle')">
        <p class="report-detail__confirm">
          {{
            t('pages.reports.deleteDraftConfirm', {
              group: detail.data.value.report.group_name,
            })
          }}
        </p>
        <template #footer>
          <UiButton variant="ghost" @click="deleteDialogOpen = false">
            {{ t('common.cancel') }}
          </UiButton>
          <UiButton
            variant="danger"
            :loading="deleteMut.isPending.value"
            @click="onConfirmDeleteDraft"
          >
            {{ t('common.delete') }}
          </UiButton>
        </template>
      </UiDialog>

      <section v-if="showReturnForm" class="report-detail__return">
        <UiTextField
          v-model="returnComment"
          :label="t('pages.reportDetail.returnReasonLabel')"
          :placeholder="t('pages.reportDetail.returnReasonPlaceholder')"
        />
        <UiButton variant="danger" :loading="returnMut.isPending.value" @click="onReturnSubmit">
          {{ t('pages.reportDetail.return') }}
        </UiButton>
      </section>

      <section v-if="actionError" class="report-detail__unmarked-banner">
        <UiStatus tone="danger" :label="actionError" />
      </section>

      <section v-if="isDraftOrReturned && !canManageDraft" class="report-detail__unmarked-banner">
        <UiStatus
          tone="neutral"
          :label="
            t('pages.reportDetail.draftOwnerNotice', {
              author: localizeUserName(detail.data.value.report.author_name),
            })
          "
        />
      </section>

      <section v-if="pendingAbsentCount > 0" class="report-detail__unmarked-banner">
        <UiStatus
          tone="wait"
          :label="t('pages.reportDetail.pendingReasonWarning', { count: pendingAbsentCount })"
        />
      </section>

      <section v-if="hasUnmarked" class="report-detail__unmarked-banner">
        <UiStatus
          tone="wait"
          :label="
            t('pages.reportDetail.unmarkedWarning', {
              count: detail.data.value.report.unmarked_count,
            })
          "
        />
      </section>

      <section class="report-detail__list">
        <div v-if="sortedItems.length > 0" class="report-detail__toolbar">
          <label class="report-detail__select-all">
            <input
              type="checkbox"
              class="report-detail__checkbox"
              :checked="allChecked"
              :indeterminate="someChecked"
              :disabled="!canEditDirectly || updateItems.isPending.value"
              @change="onToggleAll"
            />
            <span class="report-detail__select-all-label">
              {{ t('pages.reportDetail.selectAllPresent') }}
            </span>
          </label>
          <span class="report-detail__counter">
            {{
              t('pages.reportDetail.checkedCounter', {
                checked: checkedCount,
                total: totalStudents,
              })
            }}
          </span>
        </div>

        <div
          v-for="item in sortedItems"
          :key="item.id"
          class="report-detail__item"
          :class="{
            'report-detail__item--unmarked': item.state === 'unmarked',
            'report-detail__item--pending': pendingAbsentIds.has(item.student_id),
          }"
        >
          <div class="report-detail__student-wrap">
            <input
              type="checkbox"
              class="report-detail__checkbox"
              :checked="isStudentChecked(item)"
              :disabled="!canEditDirectly || updateItems.isPending.value"
              @click.stop
              @change="onToggleStudent(item)"
            />
            <div
              class="report-detail__student"
              :class="{ 'report-detail__student--clickable': canEditDirectly }"
              @click="onToggleStudent(item)"
            >
              <div class="report-detail__name-row">
                <strong class="report-detail__name">{{ item.student_name }}</strong>
                <UiStatus
                  v-if="pendingAbsentIds.has(item.student_id)"
                  tone="wait"
                  :label="t('pages.reportDetail.pickReasonBadge')"
                />
                <UiStatus
                  v-else-if="item.state === 'unmarked'"
                  tone="wait"
                  :label="t('pages.reportDetail.unmarked')"
                />
                <span v-if="item.is_group_leader" class="report-detail__badge">
                  {{ t('pages.students.leaderBadge') }}
                </span>
                <span v-if="item.document_provided" class="report-detail__badge">
                  {{ t('pages.reportDetail.documentBadge') }}
                </span>
              </div>
              <div v-if="item.reason_name || item.comment" class="report-detail__meta">
                <span v-if="item.reason_name" class="report-detail__reason">
                  {{ localizeReason(item.reason_name) }}
                </span>
                <span v-if="item.comment" class="report-detail__comment">— {{ item.comment }}</span>
                <button
                  v-if="item.state === 'absent' && canEditDirectly"
                  type="button"
                  class="report-detail__edit-reason"
                  @click.stop="openAbsenceDialog(item)"
                >
                  {{ t('pages.reportDetail.editReason') }}
                </button>
              </div>
            </div>
          </div>
          <div class="report-detail__toggle">
            <button
              type="button"
              class="report-detail__seg"
              :class="{ 'report-detail__seg--present': isStudentChecked(item) }"
              :disabled="!canEditDirectly"
              @click="markPresent(item.student_id)"
            >
              {{ t('pages.reportDetail.present') }}
            </button>
            <button
              type="button"
              class="report-detail__seg"
              :class="{
                'report-detail__seg--absent': item.state === 'absent',
                'report-detail__seg--pending': pendingAbsentIds.has(item.student_id),
              }"
              :disabled="!canEditDirectly"
              @click="openAbsenceDialog(item)"
            >
              {{ t('pages.reportDetail.absent') }}
            </button>
          </div>
        </div>
      </section>

      <section class="report-detail__history">
        <h2 class="report-detail__history-title">{{ t('pages.reportDetail.historyTitle') }}</h2>
        <div v-for="h in detail.data.value.history" :key="h.id" class="report-detail__history-row">
          <div class="report-detail__history-main">
            <span class="report-detail__history-actor">{{ localizeUserName(h.actor_name) }}</span>
            <span>
              {{ localizeAction(h.action) }}
              <em v-if="h.comment" class="report-detail__history-comment">({{ h.comment }})</em>
            </span>
            <ul v-if="h.diff && h.diff.length > 0" class="report-detail__diff-list">
              <li
                v-for="(d, idx) in h.diff"
                :key="`${h.id}-${String(idx)}`"
                class="report-detail__diff-item"
              >
                {{ formatDiffLine(d) }}
              </li>
            </ul>
          </div>
          <span class="report-detail__history-time">{{
            formatAshgabatDateTime(h.created_at)
          }}</span>
        </div>
      </section>

      <section
        v-if="changeRequests.data.value && changeRequests.data.value.length > 0"
        class="report-detail__history report-detail__requests"
      >
        <h2 class="report-detail__history-title">{{ t('pages.reportDetail.requestsTitle') }}</h2>
        <div
          v-for="cr in changeRequests.data.value"
          :key="cr.id"
          class="report-detail__history-row"
        >
          <div class="report-detail__history-main">
            <span class="report-detail__history-actor">{{ localizeUserName(cr.author_name) }}</span>
            <span>
              {{ cr.reason }}
              <em v-if="cr.decision_comment" class="report-detail__history-comment"
                >({{ cr.decision_comment }})</em
              >
            </span>
          </div>
          <UiStatus
            :tone="cr.status === 'approved' ? 'ok' : cr.status === 'rejected' ? 'danger' : 'wait'"
            :label="t(`common.changeRequestStatuses.${cr.status}`)"
          />
        </div>
      </section>
    </template>
  </main>
</template>

<style scoped>
.report-detail {
  max-width: 960px;
}

.report-detail__back {
  margin-bottom: var(--space-3);
}

.report-detail__back-link {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  text-decoration: none;
}

.report-detail__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.report-detail__return {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  margin-bottom: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.report-detail__list {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.report-detail__item {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.report-detail__item:last-child {
  border-bottom: 0;
}

.report-detail__student {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.report-detail__name {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
}

.report-detail__reason {
  font-size: var(--font-size-xs);
  color: var(--color-amber-700);
}

.report-detail__toggle {
  display: flex;
  overflow: hidden;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.report-detail__seg {
  min-width: 56px;
  height: 32px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-500);
  cursor: pointer;
  background: var(--color-surface-default);
  border: 0;
}

.report-detail__seg--present {
  color: var(--color-surface-default);
  background: var(--color-green-600);
}

.report-detail__seg--absent {
  color: var(--color-surface-default);
  background: var(--color-red-700);
}

.report-detail__history {
  padding: var(--space-4);
  margin-top: var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.report-detail__history-title {
  margin: 0 0 var(--space-3);
  font-size: var(--font-size-lg);
  color: var(--color-ink-900);
}

.report-detail__history-row {
  display: flex;
  gap: var(--space-3);
  justify-content: space-between;
  padding: var(--space-2) 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.report-detail__history-row:last-child {
  border-bottom: 0;
}

.report-detail__history-actor {
  font-weight: 600;
  color: var(--color-ink-900);
}

.report-detail__name-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.report-detail__badge {
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-radius: var(--radius-full);
}

.report-detail__meta {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  margin-top: var(--space-1);
}

.report-detail__comment {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.report-detail__edit-reason {
  padding: 0;
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  cursor: pointer;
  background: transparent;
  border: 0;
}

.report-detail__history-comment {
  margin-left: var(--space-2);
  font-style: normal;
  color: var(--color-ink-500);
}

.report-detail__history-main {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.report-detail__diff-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding-left: var(--space-4);
  margin: var(--space-1) 0 0;
  font-size: var(--font-size-xs);
  color: var(--color-ink-600);
}

.report-detail__requests {
  margin-top: var(--space-4);
}

.report-detail__unmarked-banner {
  padding: var(--space-3) var(--space-4);
  margin-bottom: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.report-detail__item--unmarked {
  background: var(--color-bg-default);
}

.report-detail__item--pending {
  background: var(--color-amber-50);
}

.report-detail__toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-default);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.report-detail__select-all {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
  cursor: pointer;
}

.report-detail__select-all-label {
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
}

.report-detail__checkbox {
  flex: none;
  width: 18px;
  height: 18px;
  accent-color: var(--color-green-600);
  cursor: pointer;
}

.report-detail__counter {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.report-detail__student-wrap {
  display: flex;
  flex: 1;
  gap: var(--space-3);
  align-items: center;
  min-width: 0;
}

.report-detail__student--clickable {
  flex: 1;
  cursor: pointer;
}

.report-detail__seg--pending {
  color: var(--color-amber-700);
  background: var(--color-amber-50);
}

.report-detail__confirm {
  margin: 0;
  font-size: var(--font-size-md);
  color: var(--color-ink-700);
}

.report-detail__history-time {
  color: var(--color-ink-400);
  font-variant-numeric: tabular-nums;
}

@media (width <= 600px) {
  .report-detail__item {
    flex-direction: column;
    gap: var(--space-3);
    align-items: stretch;
  }

  .report-detail__toggle {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }

  .report-detail__seg {
    min-height: 40px;
  }

  .report-detail__history-row {
    flex-direction: column;
    gap: var(--space-1);
  }
}
</style>
