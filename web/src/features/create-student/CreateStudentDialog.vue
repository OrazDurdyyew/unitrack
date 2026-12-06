<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs } from '@/entities/settings';
import { useDormitoriesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { useCreateStudentMutation } from '@/entities/student';
import { UiButton, UiCheckbox, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  defaultGroupId?: string | undefined;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const groups = useStudyGroupsQuery();
const dormitories = useDormitoriesQuery();
const createMut = useCreateStudentMutation();

const fullName = ref('');
const cardNumber = ref('');
const groupId = ref('');
const dormitoryId = ref('');
const dormitoryRoom = ref('');
const phone = ref('');
const isLeader = ref(false);
const customFields = ref<Record<string, unknown>>({});

const groupOptions = computed(() =>
  (groups.data.value ?? []).map((g) => ({ value: g.id, label: g.name })),
);

const dormitoryOptions = computed(() => [
  { value: '', label: t('pages.students.dormitoryNone') },
  ...(dormitories.data.value ?? [])
    .filter((d) => d.is_active)
    .map((d) => ({ value: d.id, label: d.name })),
]);

watch(
  () => [open.value, props.defaultGroupId, groups.data.value] as const,
  ([isOpen, preferredGroupId, list]) => {
    if (!isOpen) return;
    if (preferredGroupId) {
      groupId.value = preferredGroupId;
      return;
    }
    if (!groupId.value && list?.[0]) {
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
  const trimmedRoom = dormitoryRoom.value.trim();
  createMut.mutate(
    {
      full_name: fullName.value.trim(),
      student_card_number: cardNumber.value.trim(),
      group_id: groupId.value,
      is_group_leader: isLeader.value,
      dormitory_id: dormitoryId.value ? dormitoryId.value : null,
      dormitory_room: dormitoryId.value && trimmedRoom ? trimmedRoom : null,
      phone: trimmedPhone ? trimmedPhone : null,
      custom_fields: customFields.value,
    },
    {
      onSuccess: () => {
        fullName.value = '';
        cardNumber.value = '';
        dormitoryId.value = '';
        dormitoryRoom.value = '';
        phone.value = '';
        isLeader.value = false;
        customFields.value = {};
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
      <UiSelect
        v-model="dormitoryId"
        :label="t('pages.students.dormitoryLabel')"
        :options="dormitoryOptions"
      />
      <UiTextField
        v-if="dormitoryId"
        v-model="dormitoryRoom"
        :label="t('pages.students.dormitoryRoomLabel')"
      />
      <UiTextField v-model="phone" :label="t('pages.students.phoneLabel')" />
      <CustomFieldsInputs v-model="customFields" entity-type="student" />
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
