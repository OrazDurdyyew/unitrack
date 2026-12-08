<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useStudentRemovalReasonsQuery } from '@/entities/settings';
import {
  useDeleteStudentMutation,
  type DeleteStudentParams,
  type Student,
} from '@/entities/student';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  student: Student | null;
}>();

const emit = defineEmits<{
  deleted: [];
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeRemovalReason } = useLocalizer();
const reasonsQuery = useStudentRemovalReasonsQuery();
const deleteMut = useDeleteStudentMutation();

const reasonId = ref('');
const comment = ref('');
const errorMsg = ref('');

const reasonsList = computed(() => reasonsQuery.data.value ?? []);
const reasonOptions = computed(() =>
  reasonsList.value.map((r) => ({
    value: r.id,
    label: localizeRemovalReason(r.name),
  })),
);
const selectedReason = computed(
  () => reasonsList.value.find((r) => r.id === reasonId.value) ?? null,
);
const requiresComment = computed(() => Boolean(selectedReason.value?.requires_comment));

const canConfirm = computed(() => {
  if (!props.student || reasonsQuery.isPending.value) return false;
  if (reasonsList.value.length > 0 && !reasonId.value) return false;
  if (requiresComment.value && comment.value.trim().length === 0) return false;
  return true;
});

watch(open, (isOpen) => {
  if (isOpen) {
    reasonId.value = '';
    comment.value = '';
    errorMsg.value = '';
  }
});

function onConfirmDelete(): void {
  if (!props.student || !canConfirm.value) return;
  errorMsg.value = '';
  const trimmedComment = comment.value.trim();
  const payload: DeleteStudentParams = {
    id: props.student.id,
    ...(reasonId.value ? { reason_id: reasonId.value } : {}),
    ...(trimmedComment ? { comment: trimmedComment } : {}),
  };
  deleteMut.mutate(payload, {
    onSuccess: () => {
      open.value = false;
      emit('deleted');
    },
    onError: () => {
      errorMsg.value = t('common.loadError');
    },
  });
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.students.deleteTitle')">
    <div v-if="student" class="delete-student-dialog">
      <UiStatus
        tone="danger"
        :label="t('pages.students.deletePermanentWarning', { name: student.full_name })"
      />

      <div v-if="reasonsQuery.isPending.value" class="delete-student-dialog__center">
        <UiSpinner />
      </div>
      <template v-else>
        <UiSelect
          v-if="reasonOptions.length > 0"
          v-model="reasonId"
          :label="t('pages.students.deleteReasonLabel')"
          :placeholder="t('pages.students.deleteReasonPlaceholder')"
          :options="reasonOptions"
        />
        <p v-else class="delete-student-dialog__hint">
          {{ t('pages.students.deleteNoReasonsHint') }}
        </p>

        <UiTextField
          v-model="comment"
          :label="
            requiresComment
              ? t('pages.students.deleteCommentRequiredLabel')
              : t('pages.students.deleteCommentLabel')
          "
          :placeholder="t('pages.students.deleteCommentPlaceholder')"
        />
      </template>

      <UiStatus v-if="errorMsg" tone="danger" :label="errorMsg" />
    </div>

    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        variant="danger"
        :loading="deleteMut.isPending.value"
        :disabled="!canConfirm"
        @click="onConfirmDelete"
      >
        {{ t('pages.students.deleteConfirmButton') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.delete-student-dialog {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.delete-student-dialog__center {
  display: flex;
  justify-content: center;
  padding: var(--space-4);
}

.delete-student-dialog__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
