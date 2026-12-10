<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { useInstitutionSettingsQuery } from '@/entities/settings';
import {
  useCreateFacultyMutation,
  useFacultiesQuery,
  useUpdateFacultyMutation,
  type Faculty,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiDialog,
  UiEmptyState,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty } = useLocalizer();
const instQuery = useInstitutionSettingsQuery();
const facultiesQuery = useFacultiesQuery();
const createMut = useCreateFacultyMutation();
const updateMut = useUpdateFacultyMutation();

const instDefaultDuration = computed(() => instQuery.data.value?.default_duration_years ?? 5);

const dialogOpen = ref(false);
const editingId = ref<string | null>(null);
const code = ref('');
const name = ref('');
const dormMode = ref('');
const durationYears = ref('');
const errorMsg = ref('');

const dormModeOptions = computed(() => [
  { value: '', label: t('pages.settings.dormModeDefault') },
  { value: 'by_group', label: t('pages.settings.dormModeByGroup') },
  { value: 'by_room', label: t('pages.settings.dormModeByRoom') },
]);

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

function formatDormMode(mode: string | null | undefined): string {
  if (mode === 'by_group') return t('pages.settings.dormModeByGroup');
  if (mode === 'by_room') return t('pages.settings.dormModeByRoom');
  return t('pages.settings.dormModeDefault');
}

function formatDuration(years: number | null | undefined): string {
  if (!years) {
    return t('pages.settings.facultyDurationDefault', { years: instDefaultDuration.value });
  }
  return t('pages.settings.durationYearsValue', { years });
}

function openCreate(): void {
  editingId.value = null;
  code.value = '';
  name.value = '';
  dormMode.value = '';
  durationYears.value = '';
  errorMsg.value = '';
  dialogOpen.value = true;
}

function openEdit(f: Faculty): void {
  editingId.value = f.id;
  code.value = f.code;
  name.value = localizeFaculty(f.name);
  dormMode.value = f.dormitory_check_mode ?? '';
  durationYears.value = f.default_duration_years ? String(f.default_duration_years) : '';
  errorMsg.value = '';
  dialogOpen.value = true;
}

function slugCode(input: string): string {
  const clean = input
    .toUpperCase()
    .replace(/[^A-Z0-9]+/g, '')
    .slice(0, 8);
  return clean.length >= 2 ? clean : `FAC${String(Date.now()).slice(-4)}`;
}

function onSave(): void {
  if (name.value.trim().length < 2) return;
  errorMsg.value = '';
  const finalCode = code.value.trim().toUpperCase() || slugCode(name.value.trim());
  const modeVal = dormMode.value || null;
  const durVal = durationYears.value ? Number(durationYears.value) : null;
  if (editingId.value) {
    updateMut.mutate(
      {
        id: editingId.value,
        body: {
          code: finalCode,
          name: name.value.trim(),
          dormitory_check_mode: modeVal,
          default_duration_years: durVal,
        },
      },
      {
        onSuccess: () => {
          dialogOpen.value = false;
        },
        onError: () => {
          errorMsg.value = t('common.loadError');
        },
      },
    );
    return;
  }
  createMut.mutate(
    {
      code: finalCode,
      name: name.value.trim(),
      dormitory_check_mode: modeVal,
      default_duration_years: durVal,
    },
    {
      onSuccess: () => {
        dialogOpen.value = false;
      },
      onError: () => {
        errorMsg.value = t('common.loadError');
      },
    },
  );
}

function toggleActive(f: Faculty): void {
  errorMsg.value = '';
  updateMut.mutate({ id: f.id, body: { is_active: !f.is_active } });
}
</script>

<template>
  <section class="fac-tab">
    <div class="fac-tab__header">
      <p class="fac-tab__desc">{{ t('pages.settings.facultiesDesc') }}</p>
      <UiButton v-if="can('structure:write')" @click="openCreate">
        {{ t('pages.groups.createFacultyButton') }}
      </UiButton>
    </div>

    <div v-if="errorMsg" class="fac-tab__alert">
      <UiStatus tone="danger" :label="errorMsg" />
    </div>

    <div v-if="facultiesQuery.isPending.value" class="fac-tab__center"><UiSpinner /></div>
    <UiEmptyState
      v-else-if="!facultiesQuery.data.value || facultiesQuery.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="fac-tab__table">
      <thead>
        <tr>
          <th class="fac-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="fac-tab__th">{{ t('pages.settings.colCode') }}</th>
          <th class="fac-tab__th">{{ t('pages.settings.colStudyDuration') }}</th>
          <th class="fac-tab__th">{{ t('pages.settings.colDormCheckMode') }}</th>
          <th class="fac-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th v-if="can('structure:write') || can('groups:read')" class="fac-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="f in facultiesQuery.data.value" :key="f.id" class="fac-tab__row">
          <td class="fac-tab__td fac-tab__td--strong">
            <RouterLink
              v-if="can('groups:read')"
              class="fac-tab__link"
              :to="{ name: 'groups', query: { faculty_id: f.id } }"
            >
              {{ localizeFaculty(f.name) }}
            </RouterLink>
            <span v-else>{{ localizeFaculty(f.name) }}</span>
          </td>
          <td class="fac-tab__td">{{ f.code }}</td>
          <td class="fac-tab__td">{{ formatDuration(f.default_duration_years) }}</td>
          <td class="fac-tab__td">{{ formatDormMode(f.dormitory_check_mode) }}</td>
          <td class="fac-tab__td">
            <UiStatus
              :tone="f.is_active ? 'ok' : 'neutral'"
              :label="f.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td v-if="can('structure:write') || can('groups:read')" class="fac-tab__td">
            <div class="fac-tab__actions">
              <RouterLink
                v-if="can('groups:read')"
                class="fac-tab__open-link"
                :to="{ name: 'groups', query: { faculty_id: f.id } }"
              >
                {{ t('pages.groups.openGroups') }}
              </RouterLink>
              <UiButton
                v-if="can('structure:write')"
                size="sm"
                variant="ghost"
                @click="openEdit(f)"
              >
                {{ t('pages.groups.editButton') }}
              </UiButton>
              <UiButton
                v-if="can('structure:write')"
                size="sm"
                variant="ghost"
                :disabled="updateMut.isPending.value"
                @click="toggleActive(f)"
              >
                {{ f.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
              </UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog
      v-model:open="dialogOpen"
      :title="
        editingId ? t('pages.settings.editFacultyTitle') : t('pages.groups.createFacultyTitle')
      "
    >
      <form class="fac-tab__form" @submit.prevent="onSave">
        <UiTextField v-model="name" :label="t('pages.groups.facultyNameLabel')" />
        <UiTextField v-model="code" :label="t('pages.groups.facultyCodeLabel')" />
        <UiSelect
          v-model="durationYears"
          :label="t('pages.settings.facultyDurationLabel')"
          :options="durationOptions"
        />
        <UiSelect
          v-model="dormMode"
          :label="t('pages.settings.dormCheckModeLabel')"
          :options="dormModeOptions"
        />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value || updateMut.isPending.value"
          :disabled="name.trim().length < 2"
          @click="onSave"
        >
          {{ editingId ? t('common.save') : t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>
  </section>
</template>

<style scoped>
.fac-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.fac-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.fac-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.fac-tab__alert {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.fac-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.fac-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.fac-tab__th {
  padding: var(--space-3) var(--space-4);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  letter-spacing: 0.05em;
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.fac-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.fac-tab__row:last-child .fac-tab__td {
  border-bottom: 0;
}

.fac-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.fac-tab__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.fac-tab__link:hover {
  text-decoration: underline;
}

.fac-tab__open-link {
  display: inline-flex;
  align-items: center;
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
  background: var(--color-green-50);
  border-radius: var(--radius-sm);
}

.fac-tab__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.fac-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
