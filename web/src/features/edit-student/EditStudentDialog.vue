<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs } from '@/entities/settings';
import { useDormitoriesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { useUpdateStudentMutation, type Student, type StudentStatus } from '@/entities/student';
import { UiButton, UiCheckbox, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const props = defineProps<{
  student: Student | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const groups = useStudyGroupsQuery();
const dormitories = useDormitoriesQuery();
const updateMut = useUpdateStudentMutation();

const fullName = ref('');
const groupId = ref('');
const dormitoryId = ref('');
const dormitoryRoom = ref('');
const phone = ref('');
const status = ref<StudentStatus>('studying');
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

const statusOptions = computed<{ value: StudentStatus; label: string }[]>(() => [
  { value: 'studying', label: t('common.studentStatuses.studying') },
  { value: 'academic_leave', label: t('common.studentStatuses.academic_leave') },
  { value: 'expelled', label: t('common.studentStatuses.expelled') },
  { value: 'graduated', label: t('common.studentStatuses.graduated') },
]);

watch(
  () => [open.value, props.student] as const,
  ([isOpen, st]) => {
    if (!isOpen || !st) return;
    fullName.value = st.full_name;
    groupId.value = st.group_id;
    dormitoryId.value = st.dormitory_id ?? '';
    dormitoryRoom.value = st.dormitory_room ?? '';
    phone.value = st.phone ?? '';
    status.value = st.status;
    isLeader.value = st.is_group_leader;
    customFields.value = st.custom_fields ? { ...st.custom_fields } : {};
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!props.student || fullName.value.trim().length < 2) return;
  const trimmedPhone = phone.value.trim();
  const trimmedRoom = dormitoryRoom.value.trim();
  updateMut.mutate(
    {
      id: props.student.id,
      body: {
        full_name: fullName.value.trim(),
        group_id: groupId.value,
        dormitory_id: dormitoryId.value ? dormitoryId.value : null,
        dormitory_room: dormitoryId.value && trimmedRoom ? trimmedRoom : null,
        phone: trimmedPhone ? trimmedPhone : null,
        status: status.value,
        is_group_leader: isLeader.value,
        custom_fields: customFields.value,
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
  <UiDialog v-model:open="open" :title="t('pages.students.editTitle')">
    <form class="edit-student-form" @submit.prevent="onSubmit">
      <UiTextField v-model="fullName" :label="t('pages.students.colName')" />
      <UiSelect v-model="groupId" :label="t('pages.students.groupLabel')" :options="groupOptions" />
      <UiSelect
        v-model="status"
        :label="t('pages.students.statusLabel')"
        :options="statusOptions"
      />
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
        :loading="updateMut.isPending.value"
        :disabled="fullName.trim().length < 2"
        @click="onSubmit"
      >
        {{ t('common.save') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.edit-student-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
