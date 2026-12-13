<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { z } from 'zod';

import { useSessionStore } from '@/entities/session';
import { useChangeUserPasswordMutation } from '@/entities/user';
import { UiButton, UiDialog, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const session = useSessionStore();
const changeMut = useChangeUserPasswordMutation();

const dialogOpen = ref(true);
const currentPassword = ref('');
const newPassword = ref('');
const confirmPassword = ref('');
const errorMsg = ref('');

const schema = z
  .object({
    currentPassword: z.string().min(1, 'currentRequired'),
    newPassword: z.string().min(10, 'tooShort'),
    confirmPassword: z.string(),
  })
  .refine((v) => v.newPassword === v.confirmPassword, {
    message: 'mismatch',
    path: ['confirmPassword'],
  });

const canSubmit = computed(
  () =>
    currentPassword.value.length > 0 &&
    newPassword.value.length >= 10 &&
    newPassword.value === confirmPassword.value,
);

function onSubmit(): void {
  errorMsg.value = '';
  const parsed = schema.safeParse({
    currentPassword: currentPassword.value,
    newPassword: newPassword.value,
    confirmPassword: confirmPassword.value,
  });
  if (!parsed.success) {
    const issue = parsed.error.issues[0];
    const msg = issue?.message;
    const key =
      msg === 'mismatch' ? 'mismatch' : msg === 'currentRequired' ? 'currentRequired' : 'tooShort';
    errorMsg.value = t(`features.changePassword.${key}`);
    return;
  }
  const uid = session.user?.id;
  if (!uid) return;
  changeMut.mutate(
    {
      id: uid,
      currentPassword: parsed.data.currentPassword,
      newPassword: parsed.data.newPassword,
    },
    {
      onSuccess: () => {
        void session.refreshMe();
      },
      onError: (err) => {
        const msg = err instanceof Error ? err.message : '';
        errorMsg.value = msg.includes(':400')
          ? t('features.changePassword.invalidCurrent')
          : t('common.loadError');
      },
    },
  );
}
</script>

<template>
  <UiDialog
    v-model:open="dialogOpen"
    :dismissible="false"
    :title="t('features.changePassword.title')"
    :description="t('features.changePassword.description')"
  >
    <form class="change-pwd-form" @submit.prevent="onSubmit">
      <UiTextField
        v-model="currentPassword"
        type="password"
        autocomplete="current-password"
        :label="t('features.changePassword.currentPasswordLabel')"
      />
      <UiTextField
        v-model="newPassword"
        type="password"
        autocomplete="new-password"
        :label="t('features.changePassword.newPasswordLabel')"
      />
      <UiTextField
        v-model="confirmPassword"
        type="password"
        autocomplete="new-password"
        :label="t('features.changePassword.confirmPasswordLabel')"
      />
      <UiStatus v-if="errorMsg" tone="danger" :label="errorMsg" />
    </form>
    <template #footer>
      <UiButton :loading="changeMut.isPending.value" :disabled="!canSubmit" @click="onSubmit">
        {{ t('features.changePassword.submit') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.change-pwd-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
