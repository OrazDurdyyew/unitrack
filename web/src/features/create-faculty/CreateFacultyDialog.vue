<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useInstitutionSettingsQuery } from '@/entities/settings';
import { useCreateFacultyMutation } from '@/entities/structure';
import { UiButton, UiDialog, UiSelect, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const instQuery = useInstitutionSettingsQuery();
const createMut = useCreateFacultyMutation();

const code = ref('');
const name = ref('');
const durationYears = ref('');

const instDefaultDuration = computed(() => instQuery.data.value?.default_duration_years ?? 5);

const durationOptions = computed(() => [
  {
    value: '',
    label: t('pages.settings.facultyDurationDefault', { years: instDefaultDuration.value }),
  },
  ...[1, 2, 3, 4, 5, 6, 7, 8].map((years) => ({
    value: String(years),
    label: t('pages.settings.durationYearsValue', { years }),
  })),
]);

function onSubmit(): void {
  if (code.value.trim().length < 2 || name.value.trim().length < 2) return;
  createMut.mutate(
    {
      code: code.value.trim().toUpperCase(),
      name: name.value.trim(),
      default_duration_years: durationYears.value ? Number(durationYears.value) : null,
    },
    {
      onSuccess: () => {
        code.value = '';
        name.value = '';
        durationYears.value = '';
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.groups.createFacultyTitle')">
    <form class="create-faculty-form" @submit.prevent="onSubmit">
      <UiTextField v-model="code" :label="t('pages.groups.facultyCodeLabel')" />
      <UiTextField v-model="name" :label="t('pages.groups.facultyNameLabel')" />
      <UiSelect
        v-model="durationYears"
        :label="t('pages.settings.facultyDurationLabel')"
        :options="durationOptions"
      />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="createMut.isPending.value"
        :disabled="code.trim().length < 2 || name.trim().length < 2"
        @click="onSubmit"
      >
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-faculty-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
