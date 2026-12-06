<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs } from '@/entities/settings';
import {
  useUpdateStudyGroupMutation,
  type StudyGroup,
  type StudyGroupStatus,
  type StudyShift,
  type UpdateStudyGroupRequest,
} from '@/entities/structure';
import { useUsersQuery } from '@/entities/user';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  group: StudyGroup | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { can } = useAccess();
const { localizeUserName } = useLocalizer();
const canAssignCurator = computed(() => can('curators:assign') && can('users:read'));
const users = useUsersQuery(undefined, () => open.value && canAssignCurator.value);
const updateMut = useUpdateStudyGroupMutation();

const name = ref('');
const shift = ref<StudyShift>('morning');
const status = ref<StudyGroupStatus>('active');
const curatorId = ref('');
const customFields = ref<Record<string, unknown>>({});

const shiftOptions = computed<{ value: StudyShift; label: string }[]>(() => [
  { value: 'morning', label: t('common.shifts.morning') },
  { value: 'afternoon', label: t('common.shifts.afternoon') },
]);

const statusOptions = computed<{ value: StudyGroupStatus; label: string }[]>(() => [
  { value: 'active', label: t('common.groupStatuses.active') },
  { value: 'graduated', label: t('common.groupStatuses.graduated') },
  { value: 'archived', label: t('common.groupStatuses.archived') },
]);

const curatorOptions = computed(() => {
  const facId = props.group?.faculty_id;
  return [
    { value: '', label: t('pages.groups.curatorNone') },
    ...(users.data.value ?? [])
      .filter(
        (u) =>
          u.is_active &&
          u.role === 'teacher' &&
          (!u.faculty_id || !facId || u.faculty_id === facId),
      )
      .map((u) => ({
        value: u.id,
        label: localizeUserName(u.full_name, u.username),
      })),
  ];
});

watch(
  () => [open.value, props.group] as const,
  ([isOpen, grp]) => {
    if (!isOpen || !grp) return;
    name.value = grp.name;
    shift.value = grp.shift;
    status.value = grp.status;
    curatorId.value = grp.curator_id ?? '';
    customFields.value = grp.custom_fields ? { ...grp.custom_fields } : {};
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!props.group || name.value.trim().length < 2) return;
  const body: UpdateStudyGroupRequest = {
    name: name.value.trim(),
    shift: shift.value,
    status: status.value,
    custom_fields: customFields.value,
  };
  if (canAssignCurator.value) {
    body.curator_id = curatorId.value ? curatorId.value : null;
  }
  updateMut.mutate(
    {
      id: props.group.id,
      body,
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
      <UiSelect
        v-if="canAssignCurator"
        v-model="curatorId"
        :label="t('pages.groups.curatorLabel')"
        :options="curatorOptions"
      />
      <CustomFieldsInputs v-model="customFields" entity-type="study_group" />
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
