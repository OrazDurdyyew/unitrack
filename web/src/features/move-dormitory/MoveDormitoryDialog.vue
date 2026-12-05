<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useDormitoriesQuery } from '@/entities/structure';
import { useUpdateStudentMutation, type Student } from '@/entities/student';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  student: Student | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const dormitories = useDormitoriesQuery();
const updateMut = useUpdateStudentMutation();

const dormitoryId = ref('');
const dormitoryRoom = ref('');
const errorMsg = ref('');

const dormitoryOptions = computed(() => {
  const active = (dormitories.data.value ?? []).filter(
    (d) => d.is_active || d.id === props.student?.dormitory_id,
  );
  return [
    { value: '', label: t('pages.students.dormitoryNone') },
    ...active.map((d) => ({ value: d.id, label: d.name })),
  ];
});

watch(
  () => [open.value, props.student] as const,
  ([isOpen, st]) => {
    if (!isOpen || !st) return;
    dormitoryId.value = st.dormitory_id ?? '';
    dormitoryRoom.value = st.dormitory_room ?? '';
    errorMsg.value = '';
  },
  { immediate: true },
);

watch(dormitoryId, (val) => {
  if (!val) {
    dormitoryRoom.value = '';
  }
});

function onSubmit(): void {
  if (!props.student) return;
  errorMsg.value = '';
  const trimmedRoom = dormitoryRoom.value.trim();
  updateMut.mutate(
    {
      id: props.student.id,
      body: {
        dormitory_id: dormitoryId.value ? dormitoryId.value : null,
        dormitory_room: dormitoryId.value && trimmedRoom ? trimmedRoom : null,
      },
    },
    {
      onSuccess: () => {
        open.value = false;
      },
      onError: () => {
        errorMsg.value = t('common.loadError');
      },
    },
  );
}
</script>

<template>
  <UiDialog
    v-model:open="open"
    :title="
      student
        ? `${t('pages.dormitoryCheck.moveDialogTitle')} — ${student.full_name}`
        : t('pages.dormitoryCheck.moveDialogTitle')
    "
  >
    <form class="move-dorm-form" @submit.prevent="onSubmit">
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
      <UiStatus v-if="errorMsg" tone="danger" :label="errorMsg" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton :loading="updateMut.isPending.value" @click="onSubmit">
        {{ t('common.save') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.move-dorm-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
