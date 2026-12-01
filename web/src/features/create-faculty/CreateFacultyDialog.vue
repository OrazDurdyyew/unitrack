<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useCreateFacultyMutation } from '@/entities/structure';
import { UiButton, UiDialog, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const createMut = useCreateFacultyMutation();

const code = ref('');
const name = ref('');

function onSubmit(): void {
  if (code.value.trim().length < 2 || name.value.trim().length < 2) return;
  createMut.mutate(
    {
      code: code.value.trim().toUpperCase(),
      name: name.value.trim(),
    },
    {
      onSuccess: () => {
        code.value = '';
        name.value = '';
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.groups.createFacultyTitle')">
    <form class="create-faculty-form" @submit.prevent="onSubmit">
      <UiTextField v-model="code" :label="t('pages.groups.facultyCodeLabel')" />
      <UiTextField v-model="name" :label="t('pages.groups.facultyNameLabel')" />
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
.create-faculty-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
