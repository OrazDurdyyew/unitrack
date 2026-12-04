<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useAcademicYearsQuery,
  useCreateAcademicYearMutation,
  useCreateDormitoryMutation,
  useDormitoriesQuery,
  useRolloverAcademicYearMutation,
  type RolloverAcademicYearResponse,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import {
  UiButton,
  UiCheckbox,
  UiDialog,
  UiEmptyState,
  UiPageHeader,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

import CalendarTab from './CalendarTab.vue';
import CustomFieldsTab from './CustomFieldsTab.vue';
import FacultiesTab from './FacultiesTab.vue';
import InstitutionTab from './InstitutionTab.vue';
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
  | 'dormitories';
const activeTab = ref<SettingsTab>('institution');
const years = useAcademicYearsQuery();
const dormitories = useDormitoriesQuery();
const createYearMut = useCreateAcademicYearMutation();
const createDormMut = useCreateDormitoryMutation();
const rolloverMut = useRolloverAcademicYearMutation();

const yearDialogOpen = ref(false);
const yearName = ref('');
const startsOn = ref('2026-09-01');
const endsOn = ref('2027-06-30');
const isCurrent = ref(true);

const rolloverDialogOpen = ref(false);
const rolloverYearId = ref('');
const rolloverMaxCourse = ref('5');
const rolloverResult = ref<RolloverAcademicYearResponse | null>(null);

const dormDialogOpen = ref(false);
const dormName = ref('');

const yearOptions = computed(() =>
  (years.data.value ?? []).map((y) => ({
    value: y.id,
    label: y.is_current ? `${y.name} (${t('pages.settings.currentBadge')})` : y.name,
  })),
);

function openRolloverDialog(): void {
  const list = years.data.value ?? [];
  const next = list.find((y) => !y.is_current) ?? list[0];
  rolloverYearId.value = next ? next.id : '';
  rolloverMaxCourse.value = '5';
  rolloverDialogOpen.value = true;
}

function onRollover(): void {
  const mc = Number(rolloverMaxCourse.value);
  if (!rolloverYearId.value || !Number.isInteger(mc) || mc < 1 || mc > 8) return;
  rolloverMut.mutate(
    {
      academic_year_id: rolloverYearId.value,
      max_course: mc,
    },
    {
      onSuccess: (res) => {
        rolloverResult.value = res;
        rolloverDialogOpen.value = false;
      },
    },
  );
}

function onCreateYear(): void {
  if (yearName.value.trim().length < 4 || !startsOn.value || !endsOn.value) return;
  const startYear = Number(startsOn.value.slice(0, 4)) || new Date().getFullYear();
  createYearMut.mutate(
    {
      name: yearName.value.trim(),
      start_year: startYear,
      starts_at: startsOn.value,
      ends_at: endsOn.value,
      is_current: isCurrent.value,
    },
    {
      onSuccess: () => {
        yearName.value = '';
        yearDialogOpen.value = false;
      },
    },
  );
}

function onCreateDorm(): void {
  if (dormName.value.trim().length < 2) return;
  createDormMut.mutate(
    { name: dormName.value.trim() },
    {
      onSuccess: () => {
        dormName.value = '';
        dormDialogOpen.value = false;
      },
    },
  );
}
</script>

<template>
  <main class="settings-page">
    <UiPageHeader :title="t('pages.settings.title')" :subtitle="t('pages.settings.subtitle')">
      <template #actions>
        <template v-if="activeTab === 'years' && can('calendar:write')">
          <UiButton variant="ghost" @click="openRolloverDialog">
            {{ t('pages.settings.rolloverButton') }}
          </UiButton>
          <UiButton @click="yearDialogOpen = true">
            {{ t('pages.settings.addYear') }}
          </UiButton>
        </template>
        <UiButton v-else-if="activeTab === 'dormitories'" @click="dormDialogOpen = true">
          {{ t('pages.settings.addDormitory') }}
        </UiButton>
      </template>
    </UiPageHeader>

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
    </div>

    <UiDialog v-model:open="yearDialogOpen" :title="t('pages.settings.addYear')">
      <form class="settings-page__form" @submit.prevent="onCreateYear">
        <UiTextField v-model="yearName" :label="t('pages.settings.yearName')" />
        <UiTextField v-model="startsOn" :label="t('pages.settings.startsOn')" />
        <UiTextField v-model="endsOn" :label="t('pages.settings.endsOn')" />
        <UiCheckbox v-model="isCurrent" :label="t('pages.settings.isCurrent')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="yearDialogOpen = false">{{
          t('common.cancel')
        }}</UiButton>
        <UiButton
          :loading="createYearMut.isPending.value"
          :disabled="yearName.trim().length < 4"
          @click="onCreateYear"
        >
          {{ t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="rolloverDialogOpen" :title="t('pages.settings.rolloverTitle')">
      <form class="settings-page__form" @submit.prevent="onRollover">
        <p class="settings-page__hint">{{ t('pages.settings.rolloverHint') }}</p>
        <UiSelect
          v-model="rolloverYearId"
          :label="t('pages.settings.rolloverTargetYear')"
          :options="yearOptions"
        />
        <UiTextField v-model="rolloverMaxCourse" :label="t('pages.settings.rolloverMaxCourse')" />
        <UiStatus v-if="rolloverMut.isError.value" tone="danger" :label="t('common.loadError')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="rolloverDialogOpen = false">{{
          t('common.cancel')
        }}</UiButton>
        <UiButton
          :loading="rolloverMut.isPending.value"
          :disabled="!rolloverYearId"
          @click="onRollover"
        >
          {{ t('pages.settings.rolloverSubmit') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="dormDialogOpen" :title="t('pages.settings.addDormitory')">
      <form class="settings-page__form" @submit.prevent="onCreateDorm">
        <UiTextField v-model="dormName" :label="t('pages.settings.dormitoryName')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dormDialogOpen = false">{{
          t('common.cancel')
        }}</UiButton>
        <UiButton
          :loading="createDormMut.isPending.value"
          :disabled="dormName.trim().length < 2"
          @click="onCreateDorm"
        >
          {{ t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <InstitutionTab v-if="activeTab === 'institution'" />
    <FacultiesTab v-else-if="activeTab === 'faculties'" />
    <ReportTypesTab v-else-if="activeTab === 'report_types'" />
    <CalendarTab v-else-if="activeTab === 'calendar'" />
    <CustomFieldsTab v-else-if="activeTab === 'custom_fields'" />
    <RolePermissionsTab v-else-if="activeTab === 'role_permissions'" />

    <section v-else-if="activeTab === 'years'" class="settings-page__panel">
      <div v-if="rolloverResult" class="settings-page__notice">
        <UiStatus
          tone="ok"
          :label="
            t('pages.settings.rolloverDone', {
              year: rolloverResult.academic_year_name,
              promoted: rolloverResult.groups_promoted,
              graduated: rolloverResult.groups_graduated,
              students: rolloverResult.students_graduated,
            })
          "
        />
      </div>
      <div v-if="years.isPending.value" class="settings-page__state"><UiSpinner /></div>
      <UiEmptyState
        v-else-if="!years.data.value || years.data.value.length === 0"
        :title="t('common.empty')"
      />
      <div v-else class="settings-page__list">
        <div v-for="y in years.data.value" :key="y.id" class="settings-page__row">
          <strong>{{ y.name }}</strong>
          <span class="settings-page__dates">{{ y.starts_at }} — {{ y.ends_at }}</span>
          <UiStatus v-if="y.is_current" tone="ok" :label="t('pages.settings.currentBadge')" />
        </div>
      </div>
    </section>

    <section v-else class="settings-page__panel">
      <div v-if="dormitories.isPending.value" class="settings-page__state"><UiSpinner /></div>
      <UiEmptyState
        v-else-if="!dormitories.data.value || dormitories.data.value.length === 0"
        :title="t('common.empty')"
      />
      <div v-else class="settings-page__list">
        <div v-for="d in dormitories.data.value" :key="d.id" class="settings-page__row">
          <strong>{{ d.name }}</strong>
          <UiStatus
            :tone="d.is_active ? 'ok' : 'neutral'"
            :label="d.is_active ? t('common.active') : t('common.inactive')"
          />
        </div>
      </div>
    </section>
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

.settings-page__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.settings-page__panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.settings-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.settings-page__row {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
  border-bottom: 1px solid var(--color-line-default);
}

.settings-page__row:last-child {
  border-bottom: 0;
}

.settings-page__dates {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.settings-page__notice {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.settings-page__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
