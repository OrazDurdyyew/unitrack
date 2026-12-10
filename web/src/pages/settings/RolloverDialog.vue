<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateAcademicYearMutation,
  usePreviewRolloverMutation,
  useRolloverAcademicYearMutation,
  type AcademicYear,
  type RolloverAcademicYearRequest,
  type RolloverAcademicYearResponse,
  type RolloverAction,
  type RolloverActionOverride,
  type RolloverNameOverride,
  type RolloverPreviewItem,
  type RolloverPreviewResponse,
} from '@/entities/structure';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  years: AcademicYear[];
  initialTargetYearId?: string;
}>();

const emit = defineEmits<{
  done: [result: RolloverAcademicYearResponse];
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeFaculty } = useLocalizer();

const createYearMut = useCreateAcademicYearMutation();
const previewMut = usePreviewRolloverMutation();
const rolloverMut = useRolloverAcademicYearMutation();

const targetYearId = ref('');
const maxCourse = ref('');
const previewData = ref<RolloverPreviewResponse | null>(null);
const editedNames = ref<Record<string, string>>({});
const actionOverrides = ref<Record<string, RolloverAction>>({});
const selectedGroupIds = ref<Set<string>>(new Set());
const filterFaculty = ref('');
const filterCourse = ref('');

const currentYear = computed(() => props.years.find((y) => y.is_current) ?? null);

const suggestedNextStartYear = computed(() => {
  if (props.years.length === 0) return new Date().getFullYear() + 1;
  return Math.max(...props.years.map((y) => y.start_year)) + 1;
});

const suggestedNextName = computed(
  () => `${String(suggestedNextStartYear.value)}/${String(suggestedNextStartYear.value + 1)}`,
);

const hasFutureYear = computed(() => {
  const cur = currentYear.value;
  if (!cur) return props.years.length > 0;
  return props.years.some((y) => y.start_year > cur.start_year);
});

const isTargetSameAsCurrent = computed(() => currentYear.value?.id === targetYearId.value);

const coursePresetChips = ['4', '5', '6'] as const;

const isUniformCourseOverride = computed(() => {
  const mc = Number(maxCourse.value.trim());
  return maxCourse.value.trim() !== '' && Number.isInteger(mc) && mc >= 1 && mc <= 8;
});

const courseHintPrev = computed(() => {
  const mc = Number(maxCourse.value.trim());
  return Number.isInteger(mc) && mc >= 2 ? mc - 1 : 4;
});

const courseHintMax = computed(() => {
  const mc = Number(maxCourse.value.trim());
  return Number.isInteger(mc) && mc >= 1 && mc <= 8 ? mc : 5;
});

const yearOptions = computed(() =>
  [...props.years]
    .sort((a, b) => b.start_year - a.start_year)
    .map((y) => ({
      value: y.id,
      label: y.is_current ? `${y.name} (${t('pages.settings.currentBadge')})` : y.name,
    })),
);

watch(
  open,
  (isOpen) => {
    if (!isOpen) return;
    const preset = props.initialTargetYearId
      ? props.years.find((y) => y.id === props.initialTargetYearId)
      : undefined;
    const cur = currentYear.value;
    const future = cur ? props.years.find((y) => y.start_year > cur.start_year) : undefined;
    const nonCurrent = props.years.find((y) => !y.is_current);
    const chosen = preset ?? future ?? nonCurrent ?? props.years[0];
    targetYearId.value = chosen ? chosen.id : '';
    maxCourse.value = '';
    previewData.value = null;
    editedNames.value = {};
    actionOverrides.value = {};
    selectedGroupIds.value = new Set();
    filterFaculty.value = '';
    filterCourse.value = '';
    createYearMut.reset();
    previewMut.reset();
    rolloverMut.reset();
  },
  { immediate: true },
);

function onCreateNextYear(): void {
  const sy = suggestedNextStartYear.value;
  createYearMut.mutate(
    {
      name: suggestedNextName.value,
      start_year: sy,
      starts_at: `${String(sy)}-09-01`,
      ends_at: `${String(sy + 1)}-06-30`,
      is_current: false,
    },
    {
      onSuccess: (created) => {
        targetYearId.value = created.id;
      },
    },
  );
}

const facultyFilterOptions = computed(() => {
  const names = new Set<string>();
  for (const it of previewData.value?.items ?? []) {
    names.add(it.faculty_name);
  }
  return [
    { value: '', label: t('common.all') },
    ...Array.from(names)
      .sort((a, b) => a.localeCompare(b))
      .map((name) => ({ value: name, label: localizeFaculty(name) })),
  ];
});

const courseFilterOptions = computed(() => {
  const courses = new Set<number>();
  for (const it of previewData.value?.items ?? []) {
    courses.add(it.current_course);
  }
  return [
    { value: '', label: t('pages.settings.yearCourseFilterAll') },
    ...Array.from(courses)
      .sort((a, b) => a - b)
      .map((c) => ({
        value: String(c),
        label: t('pages.settings.yearCourseChip', { course: c }),
      })),
  ];
});

const filteredItems = computed(() => {
  const list = previewData.value?.items ?? [];
  return list.filter((it) => {
    if (filterFaculty.value && it.faculty_name !== filterFaculty.value) return false;
    if (filterCourse.value && String(it.current_course) !== filterCourse.value) return false;
    return true;
  });
});

const filteredSelectedCount = computed(
  () => filteredItems.value.filter((it) => selectedGroupIds.value.has(it.group_id)).length,
);

const allFilteredSelected = computed(
  () =>
    filteredItems.value.length > 0 && filteredSelectedCount.value === filteredItems.value.length,
);

const someFilteredSelected = computed(
  () => filteredSelectedCount.value > 0 && !allFilteredSelected.value,
);

function onToggleFilteredAll(): void {
  const next = new Set(selectedGroupIds.value);
  if (allFilteredSelected.value) {
    for (const it of filteredItems.value) {
      next.delete(it.group_id);
    }
  } else {
    for (const it of filteredItems.value) {
      next.add(it.group_id);
    }
  }
  selectedGroupIds.value = next;
}

function toggleGroupSelection(groupId: string): void {
  const next = new Set(selectedGroupIds.value);
  if (next.has(groupId)) {
    next.delete(groupId);
  } else {
    next.add(groupId);
  }
  selectedGroupIds.value = next;
}

function effectiveAction(item: RolloverPreviewItem): RolloverAction {
  return actionOverrides.value[item.group_id] ?? item.action;
}

function onActionChange(item: RolloverPreviewItem, nextAction: RolloverAction): void {
  actionOverrides.value = {
    ...actionOverrides.value,
    [item.group_id]: nextAction,
  };
  if (nextAction === 'promote' && editedNames.value[item.group_id] === undefined) {
    editedNames.value = {
      ...editedNames.value,
      [item.group_id]: item.proposed_name || item.current_name,
    };
  }
}

const selectionSummary = computed(() => {
  const items = previewData.value?.items ?? [];
  let promote = 0;
  let graduate = 0;
  let students = 0;
  for (const it of items) {
    if (!selectedGroupIds.value.has(it.group_id)) continue;
    students += it.students_count;
    if (effectiveAction(it) === 'graduate') graduate++;
    else promote++;
  }
  return {
    selected: selectedGroupIds.value.size,
    total: items.length,
    promote,
    graduate,
    students,
  };
});

function effectiveName(item: RolloverPreviewItem): string {
  return editedNames.value[item.group_id] ?? item.proposed_name;
}

function updateEditedName(groupId: string, val: string): void {
  editedNames.value = {
    ...editedNames.value,
    [groupId]: val,
  };
}

const conflictError = computed(() => {
  const data = previewData.value;
  if (!data) return false;

  const seenByFaculty = new Map<string, Set<string>>();
  for (const item of data.items) {
    if (!selectedGroupIds.value.has(item.group_id) || effectiveAction(item) !== 'promote') {
      continue;
    }
    const candidate = effectiveName(item).trim();
    if (!candidate) return true;
    const unchangedServerConflict = item.has_conflict && candidate === item.proposed_name;
    if (unchangedServerConflict) return true;

    let facSet = seenByFaculty.get(item.faculty_name);
    if (!facSet) {
      facSet = new Set<string>();
      seenByFaculty.set(item.faculty_name, facSet);
    }
    const normalized = candidate.toLowerCase();
    if (facSet.has(normalized)) {
      return true;
    }
    facSet.add(normalized);
  }
  return false;
});

function isRowConflict(item: RolloverPreviewItem): boolean {
  if (!selectedGroupIds.value.has(item.group_id) || effectiveAction(item) !== 'promote') {
    return false;
  }
  const data = previewData.value;
  if (!data) return false;
  const candidate = effectiveName(item).trim();
  if (!candidate) return true;
  if (item.has_conflict && candidate === item.proposed_name) return true;

  const normalized = candidate.toLowerCase();
  let matches = 0;
  for (const other of data.items) {
    if (!selectedGroupIds.value.has(other.group_id)) continue;
    if (other.faculty_name === item.faculty_name) {
      const otherName =
        effectiveAction(other) === 'promote'
          ? effectiveName(other).trim()
          : other.current_name.trim();
      if (otherName.toLowerCase() === normalized) {
        matches++;
      }
    }
  }
  return matches > 1;
}

function onPreview(): void {
  const trimmed = maxCourse.value.trim();
  const mc = trimmed ? Number(trimmed) : null;
  if (!targetYearId.value) return;
  if (mc !== null && (!Number.isInteger(mc) || mc < 1 || mc > 8)) return;
  previewMut.mutate(
    { academic_year_id: targetYearId.value, max_course: mc },
    {
      onSuccess: (res) => {
        previewData.value = res;
        filterFaculty.value = '';
        filterCourse.value = '';
        actionOverrides.value = {};
        const map: Record<string, string> = {};
        const selected = new Set<string>();
        for (const it of res.items) {
          selected.add(it.group_id);
          if (it.action === 'promote') {
            map[it.group_id] = it.proposed_name;
          }
        }
        editedNames.value = map;
        selectedGroupIds.value = selected;
      },
    },
  );
}

function onBack(): void {
  previewData.value = null;
  editedNames.value = {};
  actionOverrides.value = {};
  selectedGroupIds.value = new Set();
  filterFaculty.value = '';
  filterCourse.value = '';
  rolloverMut.reset();
}

function onConfirm(): void {
  const data = previewData.value;
  if (!data || conflictError.value || selectedGroupIds.value.size === 0) return;
  const overrides: RolloverNameOverride[] = [];
  const actOverrides: RolloverActionOverride[] = [];
  for (const it of data.items) {
    if (!selectedGroupIds.value.has(it.group_id)) continue;
    const act = effectiveAction(it);
    if (act !== it.action) {
      actOverrides.push({ group_id: it.group_id, action: act });
    }
    if (act !== 'promote') continue;
    const edited = effectiveName(it).trim();
    if (edited && edited !== it.proposed_name) {
      overrides.push({ group_id: it.group_id, new_name: edited });
    }
  }
  const payload: RolloverAcademicYearRequest = {
    academic_year_id: data.academic_year_id,
    max_course: data.max_course >= 1 ? data.max_course : null,
  };
  if (overrides.length > 0) {
    payload.overrides = overrides;
  }
  if (actOverrides.length > 0) {
    payload.action_overrides = actOverrides;
  }
  if (selectedGroupIds.value.size < data.items.length) {
    payload.group_ids = Array.from(selectedGroupIds.value);
  }
  rolloverMut.mutate(payload, {
    onSuccess: (res) => {
      emit('done', res);
      open.value = false;
    },
  });
}
</script>

<template>
  <UiDialog
    v-model:open="open"
    :title="t('pages.settings.rolloverTitle')"
    :wide="Boolean(previewData)"
  >
    <form v-if="!previewData" class="rollover-dialog__form" @submit.prevent="onPreview">
      <p class="rollover-dialog__hint">{{ t('pages.settings.rolloverHint') }}</p>

      <div v-if="!hasFutureYear" class="rollover-dialog__next-box">
        <UiStatus tone="wait" :label="t('pages.settings.rolloverNoNextYearHint')" />
        <UiButton
          type="button"
          variant="ghost"
          size="sm"
          :loading="createYearMut.isPending.value"
          @click="onCreateNextYear"
        >
          {{ t('pages.settings.rolloverCreateNextYear', { name: suggestedNextName }) }}
        </UiButton>
      </div>

      <UiSelect
        v-model="targetYearId"
        :label="t('pages.settings.rolloverTargetYear')"
        :options="yearOptions"
      />

      <UiStatus
        v-if="isTargetSameAsCurrent"
        tone="wait"
        :label="t('pages.settings.rolloverSameCurrentWarning', { next: suggestedNextName })"
      />

      <div class="rollover-dialog__course-block">
        <div class="rollover-dialog__chips">
          <button
            type="button"
            class="rollover-dialog__chip"
            :class="{ 'rollover-dialog__chip--active': !isUniformCourseOverride }"
            @click="maxCourse = ''"
          >
            {{ t('pages.settings.rolloverAutoDurationChip') }}
          </button>
          <button
            v-for="preset in coursePresetChips"
            :key="preset"
            type="button"
            class="rollover-dialog__chip"
            :class="{ 'rollover-dialog__chip--active': maxCourse === preset }"
            @click="maxCourse = preset"
          >
            {{ t('pages.settings.yearCourseChip', { course: preset }) }}
          </button>
        </div>
        <UiTextField v-model="maxCourse" :label="t('pages.settings.rolloverMaxCourse')" />
        <p class="rollover-dialog__hint">
          {{
            isUniformCourseOverride
              ? t('pages.settings.rolloverCourseRuleHint', {
                  prev: courseHintPrev,
                  max: courseHintMax,
                })
              : t('pages.settings.rolloverAutoRuleHint')
          }}
        </p>
      </div>

      <UiStatus
        v-if="previewMut.isError.value || createYearMut.isError.value"
        tone="danger"
        :label="t('common.loadError')"
      />
    </form>

    <div v-else class="rollover-dialog__preview">
      <p class="rollover-dialog__hint">{{ t('pages.settings.rolloverPreviewHint') }}</p>

      <div class="rollover-dialog__filters">
        <UiSelect
          v-model="filterFaculty"
          :label="t('pages.groups.facultyLabel')"
          :options="facultyFilterOptions"
        />
        <UiSelect
          v-model="filterCourse"
          :label="t('pages.groups.colCourse')"
          :options="courseFilterOptions"
        />
      </div>

      <div class="rollover-dialog__summary-bar">
        <label class="rollover-dialog__select-all">
          <input
            type="checkbox"
            class="rollover-dialog__checkbox"
            :checked="allFilteredSelected"
            :indeterminate="someFilteredSelected"
            :disabled="filteredItems.length === 0"
            @change="onToggleFilteredAll"
          />
          <span>
            {{
              t('pages.settings.rolloverSelectAllVisible', {
                selected: filteredSelectedCount,
                total: filteredItems.length,
              })
            }}
          </span>
        </label>
        <span class="rollover-dialog__summary-text">
          {{ t('pages.settings.rolloverSummary', selectionSummary) }}
        </span>
      </div>

      <UiStatus
        v-if="selectionSummary.selected === 0"
        tone="wait"
        :label="t('pages.settings.rolloverNothingSelected')"
      />
      <UiStatus
        v-if="conflictError"
        tone="danger"
        :label="t('pages.settings.rolloverConflictError')"
      />
      <UiStatus v-if="rolloverMut.isError.value" tone="danger" :label="t('common.loadError')" />

      <div class="rollover-dialog__table-wrap">
        <table class="rollover-dialog__table">
          <thead>
            <tr>
              <th class="rollover-dialog__th">
                <input
                  type="checkbox"
                  class="rollover-dialog__checkbox"
                  :checked="allFilteredSelected"
                  :indeterminate="someFilteredSelected"
                  :disabled="filteredItems.length === 0"
                  @change="onToggleFilteredAll"
                />
              </th>
              <th class="rollover-dialog__th">{{ t('pages.groups.facultyLabel') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColCurrentName') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColCourse') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColStudents') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColAction') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColNewName') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="item in filteredItems"
              :key="item.group_id"
              class="rollover-dialog__row"
              :class="{
                'rollover-dialog__row--skipped': !selectedGroupIds.has(item.group_id),
              }"
            >
              <td class="rollover-dialog__td">
                <input
                  type="checkbox"
                  class="rollover-dialog__checkbox"
                  :checked="selectedGroupIds.has(item.group_id)"
                  @change="toggleGroupSelection(item.group_id)"
                />
              </td>
              <td class="rollover-dialog__td">{{ localizeFaculty(item.faculty_name) }}</td>
              <td class="rollover-dialog__td rollover-dialog__td--strong">
                {{ item.current_name }}
              </td>
              <td class="rollover-dialog__td rollover-dialog__td--num">
                <div class="rollover-dialog__course-cell">
                  <span>
                    {{
                      `${String(item.current_course)} → ${
                        effectiveAction(item) === 'graduate' ? '—' : String(item.next_course)
                      }`
                    }}
                  </span>
                  <span class="rollover-dialog__duration-badge">
                    {{ t('pages.settings.durationYearBadge', { years: item.duration_years }) }}
                  </span>
                </div>
              </td>
              <td class="rollover-dialog__td rollover-dialog__td--num">
                {{ item.students_count }}
              </td>
              <td class="rollover-dialog__td">
                <UiStatus
                  v-if="!selectedGroupIds.has(item.group_id)"
                  tone="neutral"
                  :label="t('pages.settings.rolloverActionSkip')"
                />
                <select
                  v-else
                  class="rollover-dialog__action-select"
                  :class="{
                    'rollover-dialog__action-select--grad': effectiveAction(item) === 'graduate',
                  }"
                  :value="effectiveAction(item)"
                  @change="
                    onActionChange(
                      item,
                      ($event.target as HTMLSelectElement).value as RolloverAction,
                    )
                  "
                >
                  <option value="promote">
                    {{
                      t('pages.settings.rolloverActionPromoteSelect', { course: item.next_course })
                    }}
                  </option>
                  <option value="graduate">
                    {{ t('pages.settings.rolloverActionGraduateSelect') }}
                  </option>
                </select>
              </td>
              <td class="rollover-dialog__td">
                <template
                  v-if="selectedGroupIds.has(item.group_id) && effectiveAction(item) === 'promote'"
                >
                  <input
                    class="rollover-dialog__name-input"
                    :class="{ 'rollover-dialog__name-input--conflict': isRowConflict(item) }"
                    type="text"
                    :value="effectiveName(item)"
                    @input="
                      updateEditedName(item.group_id, ($event.target as HTMLInputElement).value)
                    "
                  />
                  <div v-if="isRowConflict(item)" class="rollover-dialog__conflict-note">
                    {{ t('pages.settings.rolloverConflictBadge') }}
                  </div>
                </template>
                <span v-else>—</span>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
    </div>

    <template #footer>
      <template v-if="!previewData">
        <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="previewMut.isPending.value"
          :disabled="!targetYearId"
          @click="onPreview"
        >
          {{ t('pages.settings.rolloverPreviewButton') }}
        </UiButton>
      </template>
      <template v-else>
        <UiButton variant="ghost" @click="onBack">
          {{ t('pages.settings.rolloverBackButton') }}
        </UiButton>
        <UiButton
          :loading="rolloverMut.isPending.value"
          :disabled="conflictError || selectionSummary.selected === 0"
          @click="onConfirm"
        >
          {{ t('pages.settings.rolloverSubmit') }}
        </UiButton>
      </template>
    </template>
  </UiDialog>
</template>

<style scoped>
.rollover-dialog__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.rollover-dialog__next-box {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  align-items: flex-start;
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rollover-dialog__course-block {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
}

.rollover-dialog__chips {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.rollover-dialog__chip {
  height: 30px;
  padding: 0 var(--space-3);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-full);
}

.rollover-dialog__chip--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.rollover-dialog__preview {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.rollover-dialog__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.rollover-dialog__filters {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 200px), 1fr));
  gap: var(--space-3);
}

.rollover-dialog__summary-bar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rollover-dialog__select-all {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-900);
  cursor: pointer;
}

.rollover-dialog__summary-text {
  font-size: var(--font-size-xs);
  color: var(--color-ink-600);
}

.rollover-dialog__checkbox {
  flex: none;
  width: 16px;
  height: 16px;
  accent-color: var(--color-green-600);
  cursor: pointer;
}

.rollover-dialog__table-wrap {
  max-height: 50vh;
  overflow: auto;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rollover-dialog__table {
  width: 100%;
  font-size: var(--font-size-sm);
  border-collapse: collapse;
}

.rollover-dialog__th {
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  background: var(--color-bg-default);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.rollover-dialog__td {
  padding: var(--space-2) var(--space-3);
  color: var(--color-ink-700);
  border-width: 0 0 1px;
  border-style: solid;
  border-color: var(--color-line-default);
}

.rollover-dialog__row:last-child .rollover-dialog__td {
  border-bottom: 0;
}

.rollover-dialog__row--skipped {
  opacity: 0.55;
}

.rollover-dialog__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.rollover-dialog__td--num {
  font-variant-numeric: tabular-nums;
}

.rollover-dialog__course-cell {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-1);
  align-items: center;
}

.rollover-dialog__duration-badge {
  padding: 0 var(--space-2);
  font-size: var(--font-size-xs);
  color: var(--color-ink-600);
  background: var(--color-bg-default);
  border-radius: var(--radius-full);
}

.rollover-dialog__action-select {
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-green-600);
  border-radius: var(--radius-sm);
}

.rollover-dialog__action-select--grad {
  color: var(--color-amber-700);
  background: var(--color-amber-50);
  border-color: var(--color-amber-600);
}

.rollover-dialog__name-input {
  width: 100%;
  min-width: 110px;
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-sm);
  color: var(--color-ink-900);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rollover-dialog__name-input--conflict {
  border-color: var(--color-red-600);
}

.rollover-dialog__conflict-note {
  margin-top: var(--space-1);
  font-size: var(--font-size-xs);
  color: var(--color-red-700);
}
</style>
