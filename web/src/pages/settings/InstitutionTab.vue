<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  resolveInstitutionLogoUrl,
  useDeleteInstitutionLogoMutation,
  useInstitutionSettingsQuery,
  useUpdateInstitutionMutation,
  useUploadInstitutionLogoMutation,
  type DormitoryCheckMode,
} from '@/entities/settings';
import { UiButton, UiCheckbox, UiSelect, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const MAX_LOGO_BYTES = 2 * 1024 * 1024;
const ALLOWED_LOGO_TYPES = new Set(['image/png', 'image/jpeg', 'image/webp']);

const { t } = useI18n();
const query = useInstitutionSettingsQuery();
const updateMut = useUpdateInstitutionMutation();
const uploadLogoMut = useUploadInstitutionLogoMutation();
const deleteLogoMut = useDeleteInstitutionLogoMutation();

const logoInputRef = ref<HTMLInputElement | null>(null);
const logoFeedback = ref('');
const logoError = ref('');
const logoUrl = computed(() => resolveInstitutionLogoUrl(query.data.value?.logo_url));

const institutionName = ref('');
const institutionShortName = ref('');
const defaultLocale = ref<'tk' | 'ru'>('tk');
const timezone = ref('Asia/Ashgabat');
const maxBackdateDays = ref('7');
const riskThreshold = ref('5');
const allowAdhoc = ref(true);
const dormCheckMode = ref<DormitoryCheckMode>('by_group');
const defaultDurationYears = ref('5');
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
    defaultDurationYears.value = String(val.default_duration_years);
  },
  { immediate: true },
);

const localeOptions = [
  { value: 'tk', label: 'Türkmençe' },
  { value: 'ru', label: 'Русский' },
];

const dormModeOptions = computed(() => [
  { value: 'by_group', label: t('pages.settings.dormModeByGroup') },
  { value: 'by_room', label: t('pages.settings.dormModeByRoom') },
]);

const durationOptions = computed(() =>
  [1, 2, 3, 4, 5, 6, 7, 8].map((years) => ({
    value: String(years),
    label: t('pages.settings.durationYearsValue', { years }),
  })),
);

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
      default_duration_years: Number(defaultDurationYears.value) || 5,
    },
    {
      onSuccess: () => {
        saved.value = true;
      },
    },
  );
}

function onPickLogo(): void {
  logoFeedback.value = '';
  logoError.value = '';
  logoInputRef.value?.click();
}

function onLogoFileChange(event: Event): void {
  const input = event.target as HTMLInputElement;
  const file = input.files?.[0];
  input.value = '';
  if (!file) return;

  logoFeedback.value = '';
  logoError.value = '';

  if (!ALLOWED_LOGO_TYPES.has(file.type)) {
    logoError.value = t('pages.settings.logoInvalidTypeError');
    return;
  }
  if (file.size > MAX_LOGO_BYTES) {
    logoError.value = t('pages.settings.logoTooLargeError');
    return;
  }

  uploadLogoMut.mutate(file, {
    onSuccess: () => {
      logoFeedback.value = t('pages.settings.logoUploaded');
    },
    onError: () => {
      logoError.value = t('pages.settings.logoUploadError');
    },
  });
}

function onRemoveLogo(): void {
  logoFeedback.value = '';
  logoError.value = '';
  deleteLogoMut.mutate(undefined, {
    onSuccess: () => {
      logoFeedback.value = t('pages.settings.logoRemoved');
    },
    onError: () => {
      logoError.value = t('common.loadError');
    },
  });
}
</script>

<template>
  <section class="inst-tab">
    <div v-if="query.isPending.value" class="inst-tab__center">
      <UiSpinner />
    </div>
    <form v-else class="inst-tab__form" @submit.prevent="onSave">
      <div class="inst-tab__logo-card">
        <div class="inst-tab__logo-preview">
          <img
            v-if="logoUrl"
            :src="logoUrl"
            :alt="
              institutionName || institutionShortName || t('pages.settings.institutionLogoLabel')
            "
            class="inst-tab__logo-img"
          />
          <div v-else class="inst-tab__logo-placeholder" aria-hidden="true">
            <svg
              class="inst-tab__logo-fallback-icon"
              viewBox="0 0 24 24"
              fill="none"
              stroke="currentColor"
              stroke-width="2.2"
              stroke-linecap="round"
              stroke-linejoin="round"
            >
              <path d="M5 12.5l4.5 4.5L19 7.5" />
            </svg>
          </div>
        </div>
        <div class="inst-tab__logo-body">
          <strong class="inst-tab__logo-title">{{
            t('pages.settings.institutionLogoLabel')
          }}</strong>
          <p class="inst-tab__logo-hint">{{ t('pages.settings.institutionLogoHint') }}</p>
          <input
            ref="logoInputRef"
            class="inst-tab__file-input"
            type="file"
            accept="image/png,image/jpeg,image/webp"
            @change="onLogoFileChange"
          />
          <div class="inst-tab__logo-actions">
            <UiButton
              type="button"
              variant="ghost"
              :loading="uploadLogoMut.isPending.value"
              @click="onPickLogo"
            >
              {{
                logoUrl
                  ? t('pages.settings.changeLogoButton')
                  : t('pages.settings.uploadLogoButton')
              }}
            </UiButton>
            <UiButton
              v-if="logoUrl"
              type="button"
              variant="danger"
              :loading="deleteLogoMut.isPending.value"
              @click="onRemoveLogo"
            >
              {{ t('pages.settings.removeLogoButton') }}
            </UiButton>
          </div>
          <UiStatus v-if="logoFeedback" tone="ok" :label="logoFeedback" />
          <UiStatus v-if="logoError" tone="danger" :label="logoError" />
        </div>
      </div>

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
        v-model="defaultDurationYears"
        :label="t('pages.settings.defaultDurationLabel')"
        :options="durationOptions"
      />
      <p class="inst-tab__hint">{{ t('pages.settings.defaultDurationHint') }}</p>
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

.inst-tab__logo-card {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-4);
  align-items: center;
  padding: var(--space-4);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.inst-tab__logo-preview {
  display: grid;
  flex: none;
  place-items: center;
  width: 72px;
  height: 72px;
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.inst-tab__logo-img {
  width: 100%;
  height: 100%;
  object-fit: contain;
}

.inst-tab__logo-placeholder {
  display: grid;
  place-items: center;
  width: 40px;
  height: 40px;
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-radius: var(--radius-md);
}

.inst-tab__logo-fallback-icon {
  width: 20px;
  height: 20px;
}

.inst-tab__logo-body {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: var(--space-2);
  min-width: 220px;
}

.inst-tab__logo-title {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
}

.inst-tab__logo-hint {
  margin: 0;
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}

.inst-tab__hint {
  margin: calc(var(--space-2) * -1) 0 0;
  font-size: var(--font-size-xs);
  line-height: 1.45;
  color: var(--color-ink-500);
}

.inst-tab__file-input {
  display: none;
}

.inst-tab__logo-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}
</style>
