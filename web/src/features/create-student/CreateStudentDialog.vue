<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useStudyGroupsQuery } from '@/entities/structure';
import { useCreateStudentMutation } from '@/entities/student';
import { UiButton, UiCheckbox, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const groups = useStudyGroupsQuery();
const createMut = useCreateStudentMutation();

const fullName = ref('');
const cardNumber = ref('');
const groupId = ref('');
const phone = ref('');
const isLeader = ref(false);

const groupOptions = computed(() =>
  (groups.data.value ?? []).map((g) => ({ value: g.id, label: g.name })),
);

watch(
  () => [open.value, groups.data.value] as const,
  ([isOpen, list]) => {
    if (isOpen && !groupId.value && list?.[0]) {
      groupId.value = list[0].id;
    }
  },
  { immediate: true },
);

function onSubmit(): void {
  if (fullName.value.trim().length < 2 || cardNumber.value.trim().length < 2 || !groupId.value) {
    return;
  }
  const trimmedPhone = phone.value.trim();
  createMut.mutate(
    {
      full_name: fullName.value.trim(),
      student_card_number: cardNumber.value.trim(),
      group_id: groupId.value,
      is_group_leader: isLeader.value,
      phone: trimmedPhone ? trimmedPhone : null,
    },
    {
      onSuccess: () => {
        fullName.value = '';
        cardNumber.value = '';
        phone.value = '';
        isLeader.value = false;
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.students.createTitle')">
    <form class="create-student-form" @submit.prevent="onSubmit">
      <UiTextField v-model="fullName" :label="t('pages.students.colName')" />
      <UiTextField v-model="cardNumber" :label="t('pages.students.colCard')" />
      <UiSelect v-model="groupId" :label="t('pages.students.groupLabel')" :options="groupOptions" />
      <UiTextField v-model="phone" :label="t('pages.students.phoneLabel')" />
      <UiCheckbox v-model="isLeader" :label="t('pages.students.leaderLabel')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="fullName.trim().length < 2 || cardNumber.trim().length < 2 || !groupId"
        @click="onSubmit"
      >
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-student-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
