<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useCreateChangeRequestMutation } from '@/entities/change-request';
import { useAbsenceReasonsQuery } from '@/entities/reason';
import type { ReportItem, UpdateReportItemPatch } from '@/entities/report';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiCheckbox, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  reportId: string;
  items: ReportItem[];
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeReason } = useLocalizer();
const reasons = useAbsenceReasonsQuery(false);
const createMut = useCreateChangeRequestMutation();

const justification = ref('');
const studentId = ref('');
const state = ref<'present' | 'absent'>('absent');
const reasonId = ref('');
const comment = ref('');
const documentProvided = ref(false);
const patches = ref<UpdateReportItemPatch[]>([]);

const studentOptions = computed(() =>
  props.items.map((it) => ({ value: it.student_id, label: it.student_name })),
);

const stateOptions = computed(() => [
  { value: 'present', label: t('pages.reportDetail.present') },
  { value: 'absent', label: t('pages.reportDetail.absent') },
]);

const reasonOptions = computed(() =>
  (reasons.data.value ?? []).map((r) => ({
    value: r.id,
    label: localizeReason(r.code || r.name),
  })),
);

const selectedReason = computed(() =>
  (reasons.data.value ?? []).find((r) => r.id === reasonId.value),
);

const canAddRow = computed(() => {
  if (!studentId.value) return false;
  if (state.value === 'absent') {
    if (!reasonId.value) return false;
    if (selectedReason.value?.requires_comment && comment.value.trim().length < 2) return false;
  }
  return true;
});

watch(
  () => [open.value, props.items, reasons.data.value] as const,
  ([isOpen, items, reasonList]) => {
    if (!isOpen) return;
    if (!studentId.value && items[0]) studentId.value = items[0].student_id;
    if (!reasonId.value && reasonList?.[0]) reasonId.value = reasonList[0].id;
  },
  { immediate: true },
);

function studentName(id: string): string {
  return props.items.find((it) => it.student_id === id)?.student_name ?? id;
}

function addPatch(): void {
  if (!canAddRow.value) return;
  const trimmed = comment.value.trim();
  const next: UpdateReportItemPatch =
    state.value === 'present'
      ? { student_id: studentId.value, state: 'present', reason_id: null, comment: null }
      : {
          student_id: studentId.value,
          state: 'absent',
          reason_id: reasonId.value,
          comment: trimmed ? trimmed : null,
          document_provided: selectedReason.value?.requires_document
            ? documentProvided.value
            : false,
        };
  patches.value = [...patches.value.filter((p) => p.student_id !== next.student_id), next];
  comment.value = '';
  documentProvided.value = false;
}

function removePatch(id: string): void {
  patches.value = patches.value.filter((p) => p.student_id !== id);
}

function onSubmit(): void {
  if (justification.value.trim().length < 3 || patches.value.length === 0) return;
  createMut.mutate(
    {
      report_id: props.reportId,
      reason: justification.value.trim(),
      items: patches.value,
    },
    {
      onSuccess: () => {
        justification.value = '';
        patches.value = [];
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.changeRequests.createTitle')">
    <div class="cr-form">
      <UiTextField
        v-model="justification"
        :label="t('pages.changeRequests.reasonLabel')"
        :placeholder="t('pages.changeRequests.reasonPlaceholder')"
      />

      <div class="cr-form__row-builder">
        <UiSelect
          v-model="studentId"
          :label="t('pages.changeRequests.studentLabel')"
          :options="studentOptions"
        />
        <UiSelect
          v-model="state"
          :label="t('pages.changeRequests.newStateLabel')"
          :options="stateOptions"
        />
        <template v-if="state === 'absent'">
          <UiSelect
            v-model="reasonId"
            :label="t('pages.reportDetail.reasonLabel')"
            :options="reasonOptions"
          />
          <UiCheckbox
            v-if="selectedReason?.requires_document"
            v-model="documentProvided"
            :label="t('pages.reportDetail.documentProvidedLabel')"
          />
          <UiTextField
            v-model="comment"
            :label="
              selectedReason?.requires_comment
                ? t('pages.reportDetail.commentRequiredLabel')
                : t('pages.reportDetail.commentLabel')
            "
            :placeholder="t('pages.reportDetail.commentPlaceholder')"
          />
        </template>
        <UiButton variant="ghost" size="sm" :disabled="!canAddRow" @click="addPatch">
          {{ t('pages.changeRequests.addChange') }}
        </UiButton>
      </div>

      <div v-if="patches.length > 0" class="cr-form__list">
        <span class="cr-form__list-title">
          {{ t('pages.changeRequests.changesListTitle', { count: patches.length }) }}
        </span>
        <div v-for="p in patches" :key="p.student_id" class="cr-form__item">
          <span>
            <strong>{{ studentName(p.student_id) }}</strong> —
            {{
              p.state === 'present'
                ? t('pages.reportDetail.present')
                : t('pages.reportDetail.absent')
            }}
          </span>
          <UiButton variant="ghost" size="sm" @click="removePatch(p.student_id)">
            {{ t('pages.changeRequests.removeChange') }}
          </UiButton>
        </div>
      </div>
    </div>

    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="justification.trim().length < 3 || patches.length === 0"
        @click="onSubmit"
      >
        {{ t('pages.changeRequests.submit') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.cr-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.cr-form__row-builder {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-radius: var(--radius-sm);
}

.cr-form__list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.cr-form__list-title {
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  text-transform: uppercase;
}

.cr-form__item {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-sm);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}
</style>
