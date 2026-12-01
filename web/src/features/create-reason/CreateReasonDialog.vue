<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useCreateAbsenceReasonMutation } from '@/entities/reason';
import { UiButton, UiCheckbox, UiDialog, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const createMut = useCreateAbsenceReasonMutation();

const code = ref('');
const name = ref('');
const requiresDocument = ref(false);
const requiresComment = ref(false);
const countsAsAbsence = ref(true);

function onSubmit(): void {
  if (code.value.trim().length < 2 || name.value.trim().length < 2) return;
  createMut.mutate(
    {
      code: code.value.trim().toLowerCase(),
      name: name.value.trim(),
      requires_document: requiresDocument.value,
      requires_comment: requiresComment.value,
      counts_as_absence: countsAsAbsence.value,
      sort_order: 100,
    },
    {
      onSuccess: () => {
        code.value = '';
        name.value = '';
        requiresDocument.value = false;
        requiresComment.value = false;
        countsAsAbsence.value = true;
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.reasons.createTitle')">
    <form class="create-reason-form" @submit.prevent="onSubmit">
      <UiTextField v-model="code" :label="t('pages.reasons.codeLabel')" />
      <UiTextField v-model="name" :label="t('pages.reasons.colName')" />
      <UiCheckbox v-model="requiresDocument" :label="t('pages.reasons.colDocument')" />
      <UiCheckbox v-model="requiresComment" :label="t('pages.reasons.colComment')" />
      <UiCheckbox v-model="countsAsAbsence" :label="t('pages.reasons.colCounts')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="code.trim().length < 2 || name.trim().length < 2"
        @click="onSubmit"
      >
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-reason-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
