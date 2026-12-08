<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useAccess } from '@/shared/lib/access';
import { UiPageHeader } from '@/shared/ui';

import AcademicYearsTab from './AcademicYearsTab.vue';
import CalendarTab from './CalendarTab.vue';
import CustomFieldsTab from './CustomFieldsTab.vue';
import DormitoriesTab from './DormitoriesTab.vue';
import FacultiesTab from './FacultiesTab.vue';
import InstitutionTab from './InstitutionTab.vue';
import RemovalReasonsTab from './RemovalReasonsTab.vue';
import ReportTypesTab from './ReportTypesTab.vue';
import RolePermissionsTab from './RolePermissionsTab.vue';

const { t } = useI18n();
const { can } = useAccess();
type SettingsTab =
  | 'institution'
  | 'faculties'
  | 'report_types'
  | 'calendar'
  | 'custom_fields'
  | 'role_permissions'
  | 'years'
  | 'dormitories'
  | 'removal_reasons';
const activeTab = ref<SettingsTab>('institution');
</script>

<template>
  <main class="settings-page">
    <UiPageHeader :title="t('pages.settings.title')" :subtitle="t('pages.settings.subtitle')" />

    <div class="settings-page__tabs">
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'institution' }"
        @click="activeTab = 'institution'"
      >
        {{ t('pages.settings.tabInstitution') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'faculties' }"
        @click="activeTab = 'faculties'"
      >
        {{ t('pages.settings.tabFaculties') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'report_types' }"
        @click="activeTab = 'report_types'"
      >
        {{ t('pages.settings.tabReportTypes') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'calendar' }"
        @click="activeTab = 'calendar'"
      >
        {{ t('pages.settings.tabCalendar') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'custom_fields' }"
        @click="activeTab = 'custom_fields'"
      >
        {{ t('pages.settings.tabCustomFields') }}
      </button>
      <button
        v-if="can('admins:manage')"
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'role_permissions' }"
        @click="activeTab = 'role_permissions'"
      >
        {{ t('pages.settings.tabRolePermissions') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'years' }"
        @click="activeTab = 'years'"
      >
        {{ t('pages.settings.tabYears') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'dormitories' }"
        @click="activeTab = 'dormitories'"
      >
        {{ t('pages.settings.tabDormitories') }}
      </button>
      <button
        type="button"
        class="settings-page__tab"
        :class="{ 'settings-page__tab--active': activeTab === 'removal_reasons' }"
        @click="activeTab = 'removal_reasons'"
      >
        {{ t('pages.settings.tabRemovalReasons') }}
      </button>
    </div>

    <InstitutionTab v-if="activeTab === 'institution'" />
    <FacultiesTab v-else-if="activeTab === 'faculties'" />
    <ReportTypesTab v-else-if="activeTab === 'report_types'" />
    <CalendarTab v-else-if="activeTab === 'calendar'" />
    <CustomFieldsTab v-else-if="activeTab === 'custom_fields'" />
    <RolePermissionsTab v-else-if="activeTab === 'role_permissions'" />
    <AcademicYearsTab v-else-if="activeTab === 'years'" />
    <DormitoriesTab v-else-if="activeTab === 'dormitories'" />
    <RemovalReasonsTab v-else />
  </main>
</template>

<style scoped>
.settings-page {
  max-width: 960px;
}

.settings-page__tabs {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-4);
}

.settings-page__tab {
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 500;
  color: var(--color-ink-500);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-full);
}

.settings-page__tab--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}
</style>
