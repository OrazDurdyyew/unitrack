<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useUpdateStudyGroupMutation,
  type StudyGroup,
  type StudyGroupStatus,
  type StudyShift,
} from '@/entities/structure';
import { UiButton, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  group: StudyGroup | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const updateMut = useUpdateStudyGroupMutation();

const name = ref('');
const shift = ref<StudyShift>('morning');
const status = ref<StudyGroupStatus>('active');

const shiftOptions = computed<{ value: StudyShift; label: string }[]>(() => [
  { value: 'morning', label: t('common.shifts.morning') },
  { value: 'afternoon', label: t('common.shifts.afternoon') },
]);

const statusOptions = computed<{ value: StudyGroupStatus; label: string }[]>(() => [
  { value: 'active', label: t('common.groupStatuses.active') },
  { value: 'graduated', label: t('common.groupStatuses.graduated') },
  { value: 'archived', label: t('common.groupStatuses.archived') },
]);

watch(
  () => [open.value, props.group] as const,
  ([isOpen, grp]) => {
    if (!isOpen || !grp) return;
    name.value = grp.name;
    shift.value = grp.shift;
    status.value = grp.status;
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!props.group || name.value.trim().length < 2) return;
  updateMut.mutate(
    {
      id: props.group.id,
      body: {
        name: name.value.trim(),
        shift: shift.value,
        status: status.value,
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
  <UiDialog v-model:open="open" :title="t('pages.groups.editTitle')">
    <form class="edit-group-form" @submit.prevent="onSubmit">
      <UiTextField v-model="name" :label="t('pages.groups.nameLabel')" />
      <UiSelect v-model="shift" :label="t('pages.groups.shiftLabel')" :options="shiftOptions" />
      <UiSelect v-model="status" :label="t('pages.groups.statusLabel')" :options="statusOptions" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="updateMut.isPending.value"
        :disabled="name.trim().length < 2"
        @click="onSubmit"
      >
        {{ t('common.save') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.edit-group-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
