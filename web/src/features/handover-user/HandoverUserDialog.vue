<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useHandoverUserMutation, type User } from '@/entities/user';
import { UiButton, UiDialog, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  user: User | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const handoverMut = useHandoverUserMutation();

const newUsername = ref('');
const newFullName = ref('');
const newPassword = ref('');

watch(open, (isOpen) => {
  if (isOpen) {
    newUsername.value = '';
    newFullName.value = '';
    newPassword.value = '';
    handoverMut.reset();
  }
});

const canSubmit = computed(() => {
  return (
    props.user !== null &&
    newUsername.value.trim().length >= 3 &&
    newFullName.value.trim().length >= 2 &&
    newPassword.value.length >= 10
  );
});

function onSubmit(): void {
  if (!props.user || !canSubmit.value) return;
  handoverMut.mutate(
    {
      id: props.user.id,
      body: {
        new_username: newUsername.value.trim(),
        new_full_name: newFullName.value.trim(),
        new_password: newPassword.value,
        must_change_password: true,
      },
    },
    {
      onSuccess: () => {
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.users.handoverTitle')">
    <form class="handover-form" @submit.prevent="onSubmit">
      <p v-if="user" class="handover-form__hint">
        {{ t('pages.users.handoverHint', { name: user.full_name }) }}
      </p>
      <UiTextField v-model="newFullName" :label="t('pages.users.newPersonName')" />
      <UiTextField v-model="newUsername" :label="t('pages.users.colUsername')" />
      <UiTextField v-model="newPassword" type="password" :label="t('pages.users.passwordLabel')" />
      <UiStatus v-if="handoverMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton :loading="handoverMut.isPending.value" :disabled="!canSubmit" @click="onSubmit">
        {{ t('pages.users.handoverSubmit') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.handover-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.handover-form__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
