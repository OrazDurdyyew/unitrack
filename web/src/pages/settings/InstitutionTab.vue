<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useInstitutionSettingsQuery,
  useUpdateInstitutionMutation,
  type DormitoryCheckMode,
} from '@/entities/settings';
import { UiButton, UiCheckbox, UiSelect, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const query = useInstitutionSettingsQuery();
const updateMut = useUpdateInstitutionMutation();

const institutionName = ref('');
const institutionShortName = ref('');
const defaultLocale = ref<'tk' | 'ru'>('tk');
const timezone = ref('Asia/Ashgabat');
const maxBackdateDays = ref('7');
const riskThreshold = ref('5');
const allowAdhoc = ref(true);
const dormCheckMode = ref<DormitoryCheckMode>('by_group');
const saved = ref(false);

watch(
  () => query.data.value,
  (val) => {
    if (!val) return;
    institutionName.value = val.institution_name;
    institutionShortName.value = val.institution_short_name;
    defaultLocale.value = val.default_locale;
    timezone.value = val.timezone;
    maxBackdateDays.value = String(val.max_backdate_days);
    riskThreshold.value = String(val.risk_absences_threshold);
    allowAdhoc.value = val.allow_adhoc_reports;
    dormCheckMode.value = val.dormitory_check_mode;
  },
  { immediate: true },
);

const localeOptions = [
  { value: 'tk', label: 'Türkmençe' },
  { value: 'ru', label: 'Русский' },
];

const dormModeOptions = [
  { value: 'by_group', label: t('pages.settings.dormModeByGroup') },
  { value: 'by_room', label: t('pages.settings.dormModeByRoom') },
];

function onSave(): void {
  saved.value = false;
  updateMut.mutate(
    {
      institution_name: institutionName.value.trim(),
      institution_short_name: institutionShortName.value.trim(),
      default_locale: defaultLocale.value,
      timezone: timezone.value.trim(),
      max_backdate_days: Number(maxBackdateDays.value) || 0,
      risk_absences_threshold: Number(riskThreshold.value) || 5,
      allow_adhoc_reports: allowAdhoc.value,
      dormitory_check_mode: dormCheckMode.value,
    },
    {
      onSuccess: () => {
        saved.value = true;
      },
    },
  );
}
</script>

<template>
  <section class="inst-tab">
    <div v-if="query.isPending.value" class="inst-tab__center">
      <UiSpinner />
    </div>
    <form v-else class="inst-tab__form" @submit.prevent="onSave">
      <UiTextField v-model="institutionName" :label="t('pages.settings.institutionName')" />
      <UiTextField
        v-model="institutionShortName"
        :label="t('pages.settings.institutionShortName')"
      />
      <UiSelect
        v-model="defaultLocale"
        :label="t('pages.settings.defaultLocale')"
        :options="localeOptions"
      />
      <UiTextField v-model="timezone" :label="t('pages.settings.timezone')" />
      <UiTextField v-model="maxBackdateDays" :label="t('pages.settings.maxBackdateDays')" />
      <UiTextField v-model="riskThreshold" :label="t('pages.settings.riskThreshold')" />
      <UiSelect
        v-model="dormCheckMode"
        :label="t('pages.settings.dormCheckModeLabel')"
        :options="dormModeOptions"
      />
      <UiCheckbox v-model="allowAdhoc" :label="t('pages.settings.allowAdhoc')" />

      <div class="inst-tab__actions">
        <UiButton type="submit" :loading="updateMut.isPending.value">
          {{ t('common.save') }}
        </UiButton>
        <UiStatus v-if="saved" tone="ok" :label="t('pages.settings.saved')" />
        <UiStatus v-if="updateMut.isError.value" tone="danger" :label="t('common.loadError')" />
      </div>
    </form>
  </section>
</template>

<style scoped>
.inst-tab {
  padding: var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.inst-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.inst-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  max-width: 520px;
}

.inst-tab__actions {
  display: flex;
  gap: var(--space-3);
  align-items: center;
}
</style>
