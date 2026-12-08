<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  usePreviewRolloverMutation,
  useRolloverAcademicYearMutation,
  type AcademicYear,
  type RolloverAcademicYearResponse,
  type RolloverNameOverride,
  type RolloverPreviewItem,
  type RolloverPreviewResponse,
} from '@/entities/structure';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  years: AcademicYear[];
}>();

const emit = defineEmits<{
  done: [result: RolloverAcademicYearResponse];
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { localizeFaculty } = useLocalizer();

const previewMut = usePreviewRolloverMutation();
const rolloverMut = useRolloverAcademicYearMutation();

const targetYearId = ref('');
const maxCourse = ref('5');
const previewData = ref<RolloverPreviewResponse | null>(null);
const editedNames = ref<Record<string, string>>({});

const yearOptions = computed(() =>
  props.years.map((y) => ({
    value: y.id,
    label: y.is_current ? `${y.name} (${t('pages.settings.currentBadge')})` : y.name,
  })),
);

watch(
  open,
  (isOpen) => {
    if (isOpen) {
      const next = props.years.find((y) => !y.is_current) ?? props.years[0];
      targetYearId.value = next ? next.id : '';
      maxCourse.value = '5';
      previewData.value = null;
      editedNames.value = {};
      previewMut.reset();
      rolloverMut.reset();
    }
  },
  { immediate: true },
);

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
    if (item.action !== 'promote') continue;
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
  if (item.action !== 'promote') return false;
  const data = previewData.value;
  if (!data) return false;
  const candidate = effectiveName(item).trim();
  if (!candidate) return true;
  if (item.has_conflict && candidate === item.proposed_name) return true;

  const normalized = candidate.toLowerCase();
  let matches = 0;
  for (const other of data.items) {
    if (other.faculty_name === item.faculty_name) {
      const otherName =
        other.action === 'promote' ? effectiveName(other).trim() : other.current_name.trim();
      if (otherName.toLowerCase() === normalized) {
        matches++;
      }
    }
  }
  return matches > 1;
}

function onPreview(): void {
  const mc = Number(maxCourse.value);
  if (!targetYearId.value || !Number.isInteger(mc) || mc < 1 || mc > 8) return;
  previewMut.mutate(
    { academic_year_id: targetYearId.value, max_course: mc },
    {
      onSuccess: (res) => {
        previewData.value = res;
        const map: Record<string, string> = {};
        for (const it of res.items) {
          if (it.action === 'promote') {
            map[it.group_id] = it.proposed_name;
          }
        }
        editedNames.value = map;
      },
    },
  );
}

function onBack(): void {
  previewData.value = null;
  editedNames.value = {};
  rolloverMut.reset();
}

function onConfirm(): void {
  const data = previewData.value;
  if (!data || conflictError.value) return;
  const overrides: RolloverNameOverride[] = [];
  for (const it of data.items) {
    if (it.action !== 'promote') continue;
    const edited = effectiveName(it).trim();
    if (edited && edited !== it.proposed_name) {
      overrides.push({ group_id: it.group_id, new_name: edited });
    }
  }
  rolloverMut.mutate(
    overrides.length > 0
      ? { academic_year_id: data.academic_year_id, max_course: data.max_course, overrides }
      : { academic_year_id: data.academic_year_id, max_course: data.max_course },
    {
      onSuccess: (res) => {
        emit('done', res);
        open.value = false;
      },
    },
  );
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
      <UiSelect
        v-model="targetYearId"
        :label="t('pages.settings.rolloverTargetYear')"
        :options="yearOptions"
      />
      <UiTextField v-model="maxCourse" :label="t('pages.settings.rolloverMaxCourse')" />
      <UiStatus v-if="previewMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>

    <div v-else class="rollover-dialog__preview">
      <p class="rollover-dialog__hint">{{ t('pages.settings.rolloverPreviewHint') }}</p>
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
              <th class="rollover-dialog__th">{{ t('pages.groups.facultyLabel') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColCurrentName') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColCourse') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColStudents') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColAction') }}</th>
              <th class="rollover-dialog__th">{{ t('pages.settings.rolloverColNewName') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="item in previewData.items" :key="item.group_id" class="rollover-dialog__row">
              <td class="rollover-dialog__td">{{ localizeFaculty(item.faculty_name) }}</td>
              <td class="rollover-dialog__td rollover-dialog__td--strong">
                {{ item.current_name }}
              </td>
              <td class="rollover-dialog__td rollover-dialog__td--num">
                {{ `${String(item.current_course)} → ${String(item.next_course)}` }}
              </td>
              <td class="rollover-dialog__td rollover-dialog__td--num">
                {{ item.students_count }}
              </td>
              <td class="rollover-dialog__td">
                <UiStatus
                  :tone="item.action === 'graduate' ? 'wait' : 'ok'"
                  :label="
                    item.action === 'graduate'
                      ? t('pages.settings.rolloverActionGraduate')
                      : t('pages.settings.rolloverActionPromote', { course: item.next_course })
                  "
                />
              </td>
              <td class="rollover-dialog__td">
                <template v-if="item.action === 'promote'">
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
          :disabled="conflictError"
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

.rollover-dialog__table-wrap {
  max-height: 55vh;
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
  border-bottom: 1px solid var(--color-line-default);
}

.rollover-dialog__td {
  padding: var(--space-2) var(--space-3);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.rollover-dialog__row:last-child .rollover-dialog__td {
  border-bottom: 0;
}

.rollover-dialog__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.rollover-dialog__td--num {
  font-variant-numeric: tabular-nums;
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
