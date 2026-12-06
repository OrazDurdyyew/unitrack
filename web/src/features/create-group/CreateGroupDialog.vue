<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs } from '@/entities/settings';
import {
  useCreateStudyGroupMutation,
  useFacultiesQuery,
  type CreateStudyGroupRequest,
  type StudyShift,
} from '@/entities/structure';
import { useUsersQuery } from '@/entities/user';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  defaultFacultyId?: string | undefined;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty, localizeUserName } = useLocalizer();
const canAssignCurator = computed(() => can('curators:assign') && can('users:read'));
const faculties = useFacultiesQuery();
const users = useUsersQuery(undefined, () => open.value && canAssignCurator.value);
const createMut = useCreateStudyGroupMutation();

const facultyId = ref('');
const name = ref('');
const admissionYear = ref(String(new Date().getFullYear()));
const shift = ref<StudyShift>('morning');
const curatorId = ref('');
const customFields = ref<Record<string, unknown>>({});

const facultyOptions = computed(() =>
  (faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
);

const shiftOptions = computed<{ value: StudyShift; label: string }[]>(() => [
  { value: 'morning', label: t('common.shifts.morning') },
  { value: 'afternoon', label: t('common.shifts.afternoon') },
]);

const curatorOptions = computed(() => [
  { value: '', label: t('pages.groups.curatorNone') },
  ...(users.data.value ?? [])
    .filter(
      (u) =>
        u.is_active &&
        u.role === 'teacher' &&
        (!u.faculty_id || !facultyId.value || u.faculty_id === facultyId.value),
    )
    .map((u) => ({
      value: u.id,
      label: localizeUserName(u.full_name, u.username),
    })),
]);

watch(facultyId, () => {
  curatorId.value = '';
});

watch(
  () => [open.value, props.defaultFacultyId, faculties.data.value] as const,
  ([isOpen, preferredFacultyId, list]) => {
    if (!isOpen) return;
    if (preferredFacultyId) {
      facultyId.value = preferredFacultyId;
      return;
    }
    if (!facultyId.value && list?.[0]) {
      facultyId.value = list[0].id;
    }
  },
  { immediate: true },
);

function onSubmit(): void {
  const year = Number(admissionYear.value);
  if (!facultyId.value || name.value.trim().length < 1 || !Number.isInteger(year)) return;
  const body: CreateStudyGroupRequest = {
    faculty_id: facultyId.value,
    name: name.value.trim(),
    admission_year: year,
    shift: shift.value,
    custom_fields: customFields.value,
  };
  if (canAssignCurator.value && curatorId.value) {
    body.curator_id = curatorId.value;
  }
  createMut.mutate(body, {
    onSuccess: () => {
      name.value = '';
      curatorId.value = '';
      customFields.value = {};
      open.value = false;
    },
  });
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.groups.createTitle')">
    <form class="create-group-form" @submit.prevent="onSubmit">
      <UiSelect
        v-model="facultyId"
        :label="t('pages.groups.facultyLabel')"
        :options="facultyOptions"
      />
      <UiTextField v-model="name" :label="t('pages.groups.nameLabel')" />
      <UiTextField v-model="admissionYear" :label="t('pages.groups.admissionYearLabel')" />
      <UiSelect v-model="shift" :label="t('pages.groups.shiftLabel')" :options="shiftOptions" />
      <UiSelect
        v-if="canAssignCurator"
        v-model="curatorId"
        :label="t('pages.groups.curatorLabel')"
        :options="curatorOptions"
      />
      <CustomFieldsInputs v-model="customFields" entity-type="study_group" />
      <UiStatus v-if="createMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="!facultyId || name.trim().length < 1"
        @click="onSubmit"
      >
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-group-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
