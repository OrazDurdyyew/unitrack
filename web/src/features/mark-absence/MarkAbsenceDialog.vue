<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useAbsenceReasonsQuery } from '@/entities/reason';
import type { ReportItem, UpdateReportItemPatch } from '@/entities/report';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiCheckbox, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  item: ReportItem | null;
  loading?: boolean;
}>();

const emit = defineEmits<{
  save: [patch: UpdateReportItemPatch];
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeReason } = useLocalizer();
const reasons = useAbsenceReasonsQuery(false);

const reasonId = ref('');
const comment = ref('');
const documentProvided = ref(false);

const reasonOptions = computed(() =>
  (reasons.data.value ?? []).map((r) => ({
    value: r.id,
    label: localizeReason(r.code || r.name),
  })),
);

const selectedReason = computed(() =>
  (reasons.data.value ?? []).find((r) => r.id === reasonId.value),
);

const canSubmit = computed(() => {
  if (!props.item || !reasonId.value) return false;
  if (selectedReason.value?.requires_comment && comment.value.trim().length < 2) return false;
  return true;
});

watch(
  () => [open.value, props.item, reasons.data.value] as const,
  ([isOpen, item, list]) => {
    if (!isOpen || !item) return;
    reasonId.value = item.reason_id ?? list?.[0]?.id ?? '';
    comment.value = item.comment ?? '';
    documentProvided.value = item.document_provided;
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!props.item || !canSubmit.value) return;
  const trimmed = comment.value.trim();
  emit('save', {
    student_id: props.item.student_id,
    state: 'absent',
    reason_id: reasonId.value,
    comment: trimmed ? trimmed : null,
    document_provided: selectedReason.value?.requires_document ? documentProvided.value : false,
  });
}
</script>

<template>
  <UiDialog
    v-model:open="open"
    :title="
      item
        ? `${t('pages.reportDetail.absenceDialogTitle')} — ${item.student_name}`
        : t('pages.reportDetail.absenceDialogTitle')
    "
  >
    <form class="mark-absence-form" @submit.prevent="onSubmit">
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
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton :loading="Boolean(loading)" :disabled="!canSubmit" @click="onSubmit">
        {{ t('common.save') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.mark-absence-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
