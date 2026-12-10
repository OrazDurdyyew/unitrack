<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs, useInstitutionSettingsQuery } from '@/entities/settings';
import {
  useAcademicYearsQuery,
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
const instSettings = useInstitutionSettingsQuery();
const academicYears = useAcademicYearsQuery();
const users = useUsersQuery(undefined, () => open.value && canAssignCurator.value);
const createMut = useCreateStudyGroupMutation();

const currentStartYear = computed(
  () => academicYears.data.value?.find((y) => y.is_current)?.start_year ?? new Date().getFullYear(),
);

const facultyId = ref('');
const name = ref('');
const durationYears = ref('');
const admissionYear = ref(String(currentStartYear.value));
const selectedCourse = ref('1');
const shift = ref<StudyShift>('morning');
const curatorId = ref('');
const customFields = ref<Record<string, unknown>>({});

const inheritedDuration = computed(() => {
  const fac = (faculties.data.value ?? []).find((f) => f.id === facultyId.value);
  return fac?.default_duration_years ?? instSettings.data.value?.default_duration_years ?? 5;
});

const effectiveDuration = computed(() =>
  durationYears.value ? Number(durationYears.value) : inheritedDuration.value,
);

const durationOptions = computed(() => [
  {
    value: '',
    label: t('pages.groups.durationInherited', { years: inheritedDuration.value }),
  },
  ...[1, 2, 3, 4, 5, 6, 7, 8].map((years) => ({
    value: String(years),
    label: t('pages.groups.durationYearsOption', { years }),
  })),
]);

const courseOptions = computed(() => {
  const maxC = Math.max(effectiveDuration.value, Number(selectedCourse.value) || 1);
  return Array.from({ length: maxC }, (_, i) => i + 1).map((course) => ({
    value: String(course),
    label: t('pages.settings.yearCourseChip', { course }),
  }));
});

function onCourseSelect(val: string): void {
  selectedCourse.value = val;
  const c = Number(val);
  if (Number.isInteger(c) && c >= 1) {
    admissionYear.value = String(currentStartYear.value - c + 1);
  }
}

function onAdmissionYearInput(val: string): void {
  admissionYear.value = val;
  const yr = Number(val);
  if (Number.isInteger(yr) && yr >= 2000 && yr <= 2100) {
    selectedCourse.value = String(Math.max(1, currentStartYear.value - yr + 1));
  }
}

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
    durationYears.value = '';
    selectedCourse.value = '1';
    admissionYear.value = String(currentStartYear.value);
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
    duration_years: durationYears.value ? Number(durationYears.value) : null,
    shift: shift.value,
    custom_fields: customFields.value,
  };
  if (canAssignCurator.value && curatorId.value) {
    body.curator_id = curatorId.value;
  }
  createMut.mutate(body, {
    onSuccess: () => {
      name.value = '';
      durationYears.value = '';
      selectedCourse.value = '1';
      admissionYear.value = String(currentStartYear.value);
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
      <UiSelect
        v-model="durationYears"
        :label="t('pages.groups.durationLabel')"
        :options="durationOptions"
      />
      <UiSelect
        :model-value="selectedCourse"
        :label="t('pages.groups.currentCourseLabel')"
        :options="courseOptions"
        @update:model-value="onCourseSelect"
      />
      <UiTextField
        :model-value="admissionYear"
        :label="t('pages.groups.admissionYearLabel')"
        @update:model-value="onAdmissionYearInput"
      />
      <p class="create-group-form__hint">
        {{ t('pages.groups.admissionYearHint', { year: currentStartYear }) }}
      </p>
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

.create-group-form__hint {
  margin: calc(var(--space-2) * -1) 0 0;
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}
</style>
