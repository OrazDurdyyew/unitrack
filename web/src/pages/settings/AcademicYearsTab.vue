<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useAcademicYearsQuery,
  useCreateAcademicYearMutation,
  useDeleteAcademicYearMutation,
  useRolloverAcademicYearMutation,
  useUpdateAcademicYearMutation,
  type AcademicYear,
  type RolloverAcademicYearResponse,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import {
  UiButton,
  UiCheckbox,
  UiDialog,
  UiEmptyState,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();

const years = useAcademicYearsQuery();
const createMut = useCreateAcademicYearMutation();
const updateMut = useUpdateAcademicYearMutation();
const deleteMut = useDeleteAcademicYearMutation();
const rolloverMut = useRolloverAcademicYearMutation();

const dialogOpen = ref(false);
const editingId = ref<string | null>(null);
const yearName = ref('');
const startYearInput = ref('');
const startsOn = ref('2026-09-01');
const endsOn = ref('2027-06-30');
const isCurrent = ref(false);
const formError = ref('');

const deleteDialogOpen = ref(false);
const deletingYear = ref<AcademicYear | null>(null);
const actionError = ref('');

const rolloverDialogOpen = ref(false);
const rolloverYearId = ref('');
const rolloverMaxCourse = ref('5');
const rolloverResult = ref<RolloverAcademicYearResponse | null>(null);

const yearOptions = computed(() =>
  (years.data.value ?? []).map((y) => ({
    value: y.id,
    label: y.is_current ? `${y.name} (${t('pages.settings.currentBadge')})` : y.name,
  })),
);

watch(startsOn, (val) => {
  if (!editingId.value && /^\d{4}/.test(val)) {
    startYearInput.value = val.slice(0, 4);
  }
});

function openCreate(): void {
  const curYear = new Date().getFullYear();
  editingId.value = null;
  yearName.value = `${String(curYear)}/${String(curYear + 1)}`;
  startsOn.value = `${String(curYear)}-09-01`;
  endsOn.value = `${String(curYear + 1)}-06-30`;
  startYearInput.value = String(curYear);
  isCurrent.value = (years.data.value ?? []).length === 0;
  formError.value = '';
  dialogOpen.value = true;
}

function openEdit(y: AcademicYear): void {
  editingId.value = y.id;
  yearName.value = y.name;
  startYearInput.value = String(y.start_year);
  startsOn.value = y.starts_at;
  endsOn.value = y.ends_at;
  isCurrent.value = y.is_current;
  formError.value = '';
  dialogOpen.value = true;
}

function onSave(): void {
  const name = yearName.value.trim();
  const sy = Number(startYearInput.value || startsOn.value.slice(0, 4));
  if (name.length < 4 || !startsOn.value || !endsOn.value) return;
  if (!Number.isInteger(sy) || sy < 2000 || sy > 2100) {
    formError.value = t('common.loadError');
    return;
  }
  if (endsOn.value <= startsOn.value) {
    formError.value = t('pages.settings.invalidDateRange');
    return;
  }
  formError.value = '';

  if (editingId.value) {
    updateMut.mutate(
      {
        id: editingId.value,
        body: {
          name,
          start_year: sy,
          starts_at: startsOn.value,
          ends_at: endsOn.value,
          is_current: isCurrent.value,
        },
      },
      {
        onSuccess: () => {
          dialogOpen.value = false;
        },
        onError: () => {
          formError.value = t('common.loadError');
        },
      },
    );
    return;
  }

  createMut.mutate(
    {
      name,
      start_year: sy,
      starts_at: startsOn.value,
      ends_at: endsOn.value,
      is_current: isCurrent.value,
    },
    {
      onSuccess: () => {
        dialogOpen.value = false;
      },
      onError: () => {
        formError.value = t('common.loadError');
      },
    },
  );
}

function setCurrent(y: AcademicYear): void {
  actionError.value = '';
  updateMut.mutate(
    { id: y.id, body: { is_current: true } },
    {
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function openDelete(y: AcademicYear): void {
  actionError.value = '';
  deletingYear.value = y;
  deleteDialogOpen.value = true;
}

function onConfirmDelete(): void {
  if (!deletingYear.value) return;
  deleteMut.mutate(deletingYear.value.id, {
    onSuccess: () => {
      deletingYear.value = null;
      deleteDialogOpen.value = false;
    },
    onError: (err) => {
      deleteDialogOpen.value = false;
      actionError.value =
        err instanceof Error && err.message.includes(':409')
          ? t('pages.settings.cannotDeleteCurrent')
          : t('common.loadError');
    },
  });
}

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
</script>

<template>
  <section class="years-tab">
    <div class="years-tab__header">
      <p class="years-tab__desc">{{ t('pages.settings.yearsDesc') }}</p>
      <div v-if="can('calendar:write')" class="years-tab__header-actions">
        <UiButton variant="ghost" @click="openRolloverDialog">
          {{ t('pages.settings.rolloverButton') }}
        </UiButton>
        <UiButton @click="openCreate">
          {{ t('pages.settings.addYear') }}
        </UiButton>
      </div>
    </div>

    <div v-if="rolloverResult" class="years-tab__notice">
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

    <div v-if="actionError" class="years-tab__notice">
      <UiStatus tone="danger" :label="actionError" />
    </div>

    <div v-if="years.isPending.value" class="years-tab__center">
      <UiSpinner />
    </div>
    <UiEmptyState
      v-else-if="!years.data.value || years.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="years-tab__table">
      <thead>
        <tr>
          <th class="years-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="years-tab__th">{{ t('pages.settings.colStartYear') }}</th>
          <th class="years-tab__th">{{ t('pages.settings.colPeriod') }}</th>
          <th class="years-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th v-if="can('calendar:write')" class="years-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="y in years.data.value" :key="y.id" class="years-tab__row">
          <td class="years-tab__td years-tab__td--strong">{{ y.name }}</td>
          <td class="years-tab__td years-tab__td--num">{{ y.start_year }}</td>
          <td class="years-tab__td years-tab__td--num">{{ y.starts_at }} — {{ y.ends_at }}</td>
          <td class="years-tab__td">
            <UiStatus
              :tone="y.is_current ? 'ok' : 'neutral'"
              :label="
                y.is_current ? t('pages.settings.currentBadge') : t('pages.settings.archiveBadge')
              "
            />
          </td>
          <td v-if="can('calendar:write')" class="years-tab__td">
            <div class="years-tab__actions">
              <UiButton
                v-if="!y.is_current"
                size="sm"
                variant="ghost"
                :disabled="updateMut.isPending.value"
                @click="setCurrent(y)"
              >
                {{ t('pages.settings.setCurrentButton') }}
              </UiButton>
              <UiButton size="sm" variant="ghost" @click="openEdit(y)">
                {{ t('pages.groups.editButton') }}
              </UiButton>
              <UiButton
                v-if="!y.is_current"
                size="sm"
                variant="ghost"
                :disabled="deleteMut.isPending.value"
                @click="openDelete(y)"
              >
                {{ t('pages.settings.deleteYearButton') }}
              </UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog
      v-model:open="dialogOpen"
      :title="editingId ? t('pages.settings.editYearTitle') : t('pages.settings.addYear')"
    >
      <form class="years-tab__form" @submit.prevent="onSave">
        <UiTextField v-model="yearName" :label="t('pages.settings.yearName')" />
        <UiTextField v-model="startsOn" type="date" :label="t('pages.settings.startsOn')" />
        <UiTextField v-model="endsOn" type="date" :label="t('pages.settings.endsOn')" />
        <UiTextField v-model="startYearInput" :label="t('pages.settings.startYearLabel')" />
        <UiCheckbox v-model="isCurrent" :label="t('pages.settings.isCurrent')" />
        <UiStatus v-if="formError" tone="danger" :label="formError" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value || updateMut.isPending.value"
          :disabled="yearName.trim().length < 4 || !startsOn || !endsOn"
          @click="onSave"
        >
          {{ editingId ? t('common.save') : t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="deleteDialogOpen" :title="t('pages.settings.deleteYearTitle')">
      <p v-if="deletingYear" class="years-tab__hint">
        {{ t('pages.settings.deleteYearConfirm', { name: deletingYear.name }) }}
      </p>
      <template #footer>
        <UiButton variant="ghost" @click="deleteDialogOpen = false">
          {{ t('common.cancel') }}
        </UiButton>
        <UiButton variant="danger" :loading="deleteMut.isPending.value" @click="onConfirmDelete">
          {{ t('pages.settings.deleteYearButton') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="rolloverDialogOpen" :title="t('pages.settings.rolloverTitle')">
      <form class="years-tab__form" @submit.prevent="onRollover">
        <p class="years-tab__hint">{{ t('pages.settings.rolloverHint') }}</p>
        <UiSelect
          v-model="rolloverYearId"
          :label="t('pages.settings.rolloverTargetYear')"
          :options="yearOptions"
        />
        <UiTextField v-model="rolloverMaxCourse" :label="t('pages.settings.rolloverMaxCourse')" />
        <UiStatus v-if="rolloverMut.isError.value" tone="danger" :label="t('common.loadError')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="rolloverDialogOpen = false">
          {{ t('common.cancel') }}
        </UiButton>
        <UiButton
          :loading="rolloverMut.isPending.value"
          :disabled="!rolloverYearId"
          @click="onRollover"
        >
          {{ t('pages.settings.rolloverSubmit') }}
        </UiButton>
      </template>
    </UiDialog>
  </section>
</template>

<style scoped>
.years-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.years-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.years-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.years-tab__header-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.years-tab__notice {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.years-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.years-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.years-tab__th {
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

.years-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.years-tab__row:last-child .years-tab__td {
  border-bottom: 0;
}

.years-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.years-tab__td--num {
  font-variant-numeric: tabular-nums;
}

.years-tab__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.years-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.years-tab__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
