<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { CustomFieldsInputs, useInstitutionSettingsQuery } from '@/entities/settings';
import {
  useAcademicYearsQuery,
  useFacultiesQuery,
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
const faculties = useFacultiesQuery();
const instSettings = useInstitutionSettingsQuery();
const academicYears = useAcademicYearsQuery();
const users = useUsersQuery(undefined, () => open.value && canAssignCurator.value);
const updateMut = useUpdateStudyGroupMutation();

const currentStartYear = computed(
  () => academicYears.data.value?.find((y) => y.is_current)?.start_year ?? new Date().getFullYear(),
);

const name = ref('');
const durationYears = ref('');
const admissionYear = ref('');
const selectedCourse = ref('1');
const shift = ref<StudyShift>('morning');
const status = ref<StudyGroupStatus>('active');
const curatorId = ref('');
const customFields = ref<Record<string, unknown>>({});

const inheritedDuration = computed(() => {
  const facId = props.group?.faculty_id;
  const fac = facId ? (faculties.data.value ?? []).find((f) => f.id === facId) : undefined;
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
    durationYears.value = grp.duration_years ? String(grp.duration_years) : '';
    admissionYear.value = String(grp.admission_year);
    selectedCourse.value = String(grp.course);
    shift.value = grp.shift;
    status.value = grp.status;
    curatorId.value = grp.curator_id ?? '';
    customFields.value = grp.custom_fields ? { ...grp.custom_fields } : {};
  },
  { immediate: true },
);

function onSubmit(): void {
  const admYr = Number(admissionYear.value);
  if (!props.group || name.value.trim().length < 2 || !Number.isInteger(admYr)) return;
  const body: UpdateStudyGroupRequest = {
    name: name.value.trim(),
    admission_year: admYr,
    duration_years: durationYears.value ? Number(durationYears.value) : null,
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
      <p class="edit-group-form__hint">
        {{ t('pages.groups.admissionYearHint', { year: currentStartYear }) }}
      </p>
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

.edit-group-form__hint {
  margin: calc(var(--space-2) * -1) 0 0;
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}
</style>
