<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import {
  useAcademicYearsQuery,
  useCreateAcademicYearMutation,
  useDeleteAcademicYearMutation,
  useFacultiesQuery,
  useStudyGroupsQuery,
  useUpdateAcademicYearMutation,
  type AcademicYear,
  type RolloverAcademicYearResponse,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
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

import RolloverDialog from './RolloverDialog.vue';

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty } = useLocalizer();

const years = useAcademicYearsQuery();
const facultiesQuery = useFacultiesQuery();
const groupsQuery = useStudyGroupsQuery();
const createMut = useCreateAcademicYearMutation();
const updateMut = useUpdateAcademicYearMutation();
const deleteMut = useDeleteAcademicYearMutation();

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
const rolloverPresetYearId = ref('');
const rolloverResult = ref<RolloverAcademicYearResponse | null>(null);

const selectedYearId = ref('');
const filterFacultyId = ref('');
const filterCourse = ref<'all' | 'graduated' | number>('all');

const sortedYears = computed(() =>
  [...(years.data.value ?? [])].sort((a, b) => b.start_year - a.start_year),
);

const currentYear = computed(() => sortedYears.value.find((y) => y.is_current) ?? null);

watch(
  sortedYears,
  (list) => {
    if (list.length === 0) {
      selectedYearId.value = '';
      return;
    }
    if (!selectedYearId.value || !list.some((y) => y.id === selectedYearId.value)) {
      const def = list.find((y) => y.is_current) ?? list[0];
      selectedYearId.value = def ? def.id : '';
    }
  },
  { immediate: true },
);

watch(selectedYearId, () => {
  filterFacultyId.value = '';
  filterCourse.value = 'all';
});

const selectedYear = computed(
  () => sortedYears.value.find((y) => y.id === selectedYearId.value) ?? null,
);

const facultyNameById = computed(() => {
  const m = new Map<string, string>();
  for (const f of facultiesQuery.data.value ?? []) {
    m.set(f.id, f.name);
  }
  return m;
});

function yearStatusTone(y: AcademicYear): 'ok' | 'wait' | 'neutral' {
  if (y.is_current) return 'ok';
  if (currentYear.value && y.start_year > currentYear.value.start_year) return 'wait';
  return 'neutral';
}

function yearStatusLabel(y: AcademicYear): string {
  if (y.is_current) return t('pages.settings.currentBadge');
  if (currentYear.value && y.start_year > currentYear.value.start_year) {
    return t('pages.settings.futureBadge');
  }
  return t('pages.settings.archiveBadge');
}

function groupCourseInSelectedYear(admissionYear: number): number {
  const sy = selectedYear.value?.start_year;
  if (!sy) return 1;
  return Math.max(1, sy - admissionYear + 1);
}

const yearGroups = computed(() => {
  const yr = selectedYear.value;
  if (!yr) return [];
  return (groupsQuery.data.value ?? []).filter((g) => g.admission_year <= yr.start_year);
});

const yearFacultyOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(facultiesQuery.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
]);

function isGroupGraduatedInSelectedYear(g: {
  admission_year: number;
  status: string;
  effective_duration_years: number;
}): boolean {
  return (
    g.status === 'graduated' ||
    groupCourseInSelectedYear(g.admission_year) > g.effective_duration_years
  );
}

const availableCoursesInYear = computed(() => {
  const set = new Set<number>();
  for (const g of yearGroups.value) {
    if (!isGroupGraduatedInSelectedYear(g)) {
      set.add(groupCourseInSelectedYear(g.admission_year));
    }
  }
  return Array.from(set).sort((a, b) => a - b);
});

const yearStats = computed(() => {
  const facultySet = new Set<string>();
  let activeCount = 0;
  let graduatedCount = 0;
  for (const g of yearGroups.value) {
    facultySet.add(g.faculty_id);
    if (isGroupGraduatedInSelectedYear(g)) graduatedCount++;
    else activeCount++;
  }
  return {
    faculties: facultySet.size,
    active: activeCount,
    graduated: graduatedCount,
  };
});

const filteredYearGroups = computed(() =>
  yearGroups.value
    .filter((g) => {
      if (filterFacultyId.value && g.faculty_id !== filterFacultyId.value) return false;
      if (filterCourse.value === 'graduated') return isGroupGraduatedInSelectedYear(g);
      if (typeof filterCourse.value === 'number') {
        return (
          !isGroupGraduatedInSelectedYear(g) &&
          groupCourseInSelectedYear(g.admission_year) === filterCourse.value
        );
      }
      return true;
    })
    .sort((a, b) => a.name.localeCompare(b.name, undefined, { numeric: true })),
);

watch(startsOn, (val) => {
  if (!editingId.value && /^\d{4}/.test(val)) {
    startYearInput.value = val.slice(0, 4);
  }
});

function openCreate(): void {
  const list = sortedYears.value;
  const nextYear =
    list.length > 0 ? Math.max(...list.map((y) => y.start_year)) + 1 : new Date().getFullYear();
  editingId.value = null;
  yearName.value = `${String(nextYear)}/${String(nextYear + 1)}`;
  startsOn.value = `${String(nextYear)}-09-01`;
  endsOn.value = `${String(nextYear + 1)}-06-30`;
  startYearInput.value = String(nextYear);
  isCurrent.value = list.length === 0;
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
      onSuccess: (created) => {
        selectedYearId.value = created.id;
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
      onSuccess: () => {
        selectedYearId.value = y.id;
      },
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

function openRolloverDialog(presetId = ''): void {
  rolloverPresetYearId.value = presetId;
  rolloverDialogOpen.value = true;
}

function onRolloverDone(res: RolloverAcademicYearResponse): void {
  rolloverResult.value = res;
  selectedYearId.value = res.academic_year_id;
}
</script>

<template>
  <div class="years-tab-wrap">
    <section class="years-tab">
      <div class="years-tab__header">
        <p class="years-tab__desc">{{ t('pages.settings.yearsDesc') }}</p>
        <div v-if="can('calendar:write')" class="years-tab__header-actions">
          <UiButton variant="ghost" @click="openRolloverDialog('')">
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
      <UiEmptyState v-else-if="sortedYears.length === 0" :title="t('common.empty')" />
      <table v-else class="years-tab__table">
        <thead>
          <tr>
            <th class="years-tab__th">{{ t('pages.settings.colName') }}</th>
            <th class="years-tab__th">{{ t('pages.settings.colStartYear') }}</th>
            <th class="years-tab__th">{{ t('pages.settings.colPeriod') }}</th>
            <th class="years-tab__th">{{ t('pages.settings.colStatus') }}</th>
            <th class="years-tab__th">{{ t('pages.users.colActions') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="y in sortedYears"
            :key="y.id"
            class="years-tab__row"
            :class="{ 'years-tab__row--selected': selectedYearId === y.id }"
            @click="selectedYearId = y.id"
          >
            <td class="years-tab__td years-tab__td--strong">{{ y.name }}</td>
            <td class="years-tab__td years-tab__td--num">{{ y.start_year }}</td>
            <td class="years-tab__td years-tab__td--num">{{ y.starts_at }} — {{ y.ends_at }}</td>
            <td class="years-tab__td">
              <UiStatus :tone="yearStatusTone(y)" :label="yearStatusLabel(y)" />
            </td>
            <td class="years-tab__td" @click.stop>
              <div class="years-tab__actions">
                <UiButton
                  size="sm"
                  :variant="selectedYearId === y.id ? 'primary' : 'ghost'"
                  @click="selectedYearId = y.id"
                >
                  {{ t('pages.settings.openYearButton') }}
                </UiButton>
                <UiButton
                  v-if="can('calendar:write') && !y.is_current"
                  size="sm"
                  variant="ghost"
                  :disabled="updateMut.isPending.value"
                  @click="setCurrent(y)"
                >
                  {{ t('pages.settings.setCurrentButton') }}
                </UiButton>
                <UiButton
                  v-if="can('calendar:write')"
                  size="sm"
                  variant="ghost"
                  @click="openEdit(y)"
                >
                  {{ t('pages.groups.editButton') }}
                </UiButton>
                <UiButton
                  v-if="can('calendar:write') && !y.is_current"
                  size="sm"
                  variant="danger"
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
    </section>

    <section v-if="selectedYear" class="years-tab__workspace">
      <div class="years-tab__ws-head">
        <div>
          <div class="years-tab__ws-title-row">
            <h3 class="years-tab__ws-title">
              {{ t('pages.settings.selectedYearTitle', { name: selectedYear.name }) }}
            </h3>
            <UiStatus :tone="yearStatusTone(selectedYear)" :label="yearStatusLabel(selectedYear)" />
          </div>
          <p class="years-tab__desc">{{ selectedYear.starts_at }} — {{ selectedYear.ends_at }}</p>
        </div>

        <div class="years-tab__ws-actions">
          <RouterLink
            class="years-tab__report-link"
            :to="{
              path: '/reports',
              query: { date_from: selectedYear.starts_at, date_to: selectedYear.ends_at },
            }"
          >
            {{ t('pages.settings.yearReportsLink') }}
          </RouterLink>
          <UiButton
            v-if="can('calendar:write') && !selectedYear.is_current"
            size="sm"
            @click="openRolloverDialog(selectedYear.id)"
          >
            {{ t('pages.settings.rolloverToThisYear') }}
          </UiButton>
        </div>
      </div>

      <div class="years-tab__stats">
        <UiStatus
          tone="neutral"
          :label="t('pages.settings.yearFacultiesCount', { count: yearStats.faculties })"
        />
        <UiStatus
          tone="ok"
          :label="t('pages.settings.yearActiveGroupsCount', { count: yearStats.active })"
        />
        <UiStatus
          v-if="yearStats.graduated > 0"
          tone="wait"
          :label="t('pages.settings.yearGraduatedGroupsCount', { count: yearStats.graduated })"
        />
      </div>

      <div class="years-tab__ws-filters">
        <UiSelect
          v-model="filterFacultyId"
          :label="t('pages.groups.facultyFilterLabel')"
          :options="yearFacultyOptions"
        />
        <div class="years-tab__course-chips">
          <button
            type="button"
            class="years-tab__chip"
            :class="{ 'years-tab__chip--active': filterCourse === 'all' }"
            @click="filterCourse = 'all'"
          >
            {{ t('pages.settings.yearCourseFilterAll') }}
          </button>
          <button
            v-for="course in availableCoursesInYear"
            :key="course"
            type="button"
            class="years-tab__chip"
            :class="{ 'years-tab__chip--active': filterCourse === course }"
            @click="filterCourse = course"
          >
            {{ t('pages.settings.yearCourseChip', { course }) }}
          </button>
          <button
            v-if="yearStats.graduated > 0"
            type="button"
            class="years-tab__chip"
            :class="{ 'years-tab__chip--active': filterCourse === 'graduated' }"
            @click="filterCourse = 'graduated'"
          >
            {{ t('pages.settings.yearGraduatedChip') }}
          </button>
        </div>
      </div>

      <div v-if="groupsQuery.isPending.value" class="years-tab__center">
        <UiSpinner />
      </div>
      <UiEmptyState
        v-else-if="filteredYearGroups.length === 0"
        :title="t('pages.settings.yearNoGroupsInFilter')"
      />
      <table v-else class="years-tab__table">
        <thead>
          <tr>
            <th class="years-tab__th">{{ t('pages.groups.colName') }}</th>
            <th class="years-tab__th">{{ t('pages.groups.facultyLabel') }}</th>
            <th class="years-tab__th">{{ t('pages.groups.colCourse') }}</th>
            <th class="years-tab__th">{{ t('pages.groups.admissionYearLabel') }}</th>
            <th class="years-tab__th">{{ t('pages.groups.colShift') }}</th>
            <th class="years-tab__th">{{ t('pages.groups.colStatus') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in filteredYearGroups" :key="g.id" class="years-tab__row">
            <td class="years-tab__td years-tab__td--strong">
              <RouterLink class="years-tab__group-link" :to="`/groups/${g.id}`">
                {{ g.name }}
              </RouterLink>
            </td>
            <td class="years-tab__td">
              {{ localizeFaculty(facultyNameById.get(g.faculty_id) ?? '—') }}
            </td>
            <td class="years-tab__td">
              {{
                isGroupGraduatedInSelectedYear(g)
                  ? `${t('pages.settings.rolloverActionGraduate')} (${String(g.effective_duration_years)})`
                  : `${String(groupCourseInSelectedYear(g.admission_year))} / ${String(g.effective_duration_years)}`
              }}
            </td>
            <td class="years-tab__td years-tab__td--num">{{ g.admission_year }}</td>
            <td class="years-tab__td">{{ t(`common.shifts.${g.shift}`) }}</td>
            <td class="years-tab__td">
              <UiStatus
                :tone="g.status === 'active' ? 'ok' : 'wait'"
                :label="t(`common.groupStatuses.${g.status}`)"
              />
            </td>
          </tr>
        </tbody>
      </table>
    </section>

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

    <RolloverDialog
      v-model:open="rolloverDialogOpen"
      :years="sortedYears"
      :initial-target-year-id="rolloverPresetYearId"
      @done="onRolloverDone"
    />
  </div>
</template>

<style scoped>
.years-tab-wrap {
  display: flex;
  flex-direction: column;
  gap: var(--space-5);
}

.years-tab,
.years-tab__workspace {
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
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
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
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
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
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.years-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.years-tab__row {
  cursor: pointer;
}

.years-tab__row:hover {
  background: var(--color-bg-default);
}

.years-tab__row--selected {
  background: var(--color-green-50);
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

.years-tab__ws-head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.years-tab__ws-title-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  margin-bottom: var(--space-1);
}

.years-tab__ws-title {
  margin: 0;
  font-size: var(--font-size-lg);
  color: var(--color-ink-900);
}

.years-tab__ws-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.years-tab__report-link {
  display: inline-flex;
  align-items: center;
  height: 32px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.years-tab__report-link:hover {
  background: var(--color-green-50);
}

.years-tab__stats {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  padding: var(--space-3) var(--space-4);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.years-tab__ws-filters {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: flex-end;
  padding: var(--space-3) var(--space-4);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.years-tab__course-chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.years-tab__chip {
  height: 34px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.years-tab__chip--active {
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.years-tab__group-link {
  color: var(--color-green-700);
  text-decoration: none;
}

.years-tab__group-link:hover {
  text-decoration: underline;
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
