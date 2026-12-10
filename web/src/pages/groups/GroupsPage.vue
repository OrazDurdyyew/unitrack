<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { formatCustomFieldValue, useCustomFieldsQuery } from '@/entities/settings';
import { useFacultiesQuery, useStudyGroupsQuery, type StudyGroup } from '@/entities/structure';
import { CreateFacultyDialog } from '@/features/create-faculty';
import { CreateGroupDialog } from '@/features/create-group';
import { EditGroupDialog } from '@/features/edit-group';
import { ImportStudentsDialog } from '@/features/import-students';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiEmptyState,
  UiPageHeader,
  UiSelect,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const route = useRoute();
const router = useRouter();
const session = useSessionStore();
const { localizeFaculty } = useLocalizer();

const search = ref('');
const selectedFacultyId = ref(
  typeof route.query.faculty_id === 'string' ? route.query.faculty_id : '',
);
const selectedCourseFilter = ref('');
const createGroupOpen = ref(false);
const createFacultyOpen = ref(false);
const importGroupsOpen = ref(false);
const editGroupOpen = ref(false);
const editingGroup = ref<StudyGroup | null>(null);

const canPickFaculty = computed(() => !session.user?.faculty_id);
const effectiveFacultyId = computed<string | undefined>(() => {
  if (selectedFacultyId.value) return selectedFacultyId.value;
  return session.user?.faculty_id ?? undefined;
});

const faculties = useFacultiesQuery();
const groups = useStudyGroupsQuery(effectiveFacultyId, search);
const customFieldsQuery = useCustomFieldsQuery('study_group', false);
const activeCustomFields = computed(() =>
  (customFieldsQuery.data.value ?? []).filter((f) => f.is_active),
);

const facultyOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.name),
  })),
]);

const courseFilterOptions = computed(() => {
  const courses = new Set<number>();
  let hasGraduated = false;
  for (const g of groups.data.value ?? []) {
    if (g.status === 'graduated') {
      hasGraduated = true;
    } else if (g.status === 'active') {
      courses.add(g.course);
    }
  }
  const opts = [
    { value: '', label: t('pages.settings.yearCourseFilterAll') },
    ...Array.from(courses)
      .sort((a, b) => a - b)
      .map((c) => ({
        value: String(c),
        label: t('pages.settings.yearCourseChip', { course: c }),
      })),
  ];
  if (hasGraduated) {
    opts.push({ value: 'graduated', label: t('pages.settings.yearGraduatedChip') });
  }
  return opts;
});

const filteredGroups = computed(() => {
  const list = groups.data.value ?? [];
  if (!selectedCourseFilter.value) return list;
  if (selectedCourseFilter.value === 'graduated') {
    return list.filter((g) => g.status === 'graduated');
  }
  const c = Number(selectedCourseFilter.value);
  return list.filter((g) => g.status === 'active' && g.course === c);
});

watch(
  () => route.query.faculty_id,
  (qVal) => {
    const next = typeof qVal === 'string' ? qVal : '';
    if (next !== selectedFacultyId.value) {
      selectedFacultyId.value = next;
    }
  },
);

watch(selectedFacultyId, (fid) => {
  const current = typeof route.query.faculty_id === 'string' ? route.query.faculty_id : '';
  if (fid === current) return;
  const nextQuery = { ...route.query };
  if (fid) {
    nextQuery.faculty_id = fid;
  } else {
    delete nextQuery.faculty_id;
  }
  void router.replace({ query: nextQuery });
});

function openEdit(g: StudyGroup): void {
  editingGroup.value = g;
  editGroupOpen.value = true;
}

function statusTone(status: string): 'ok' | 'neutral' | 'wait' {
  if (status === 'active') return 'ok';
  if (status === 'graduated') return 'wait';
  return 'neutral';
}
</script>

<template>
  <main class="groups-page">
    <UiPageHeader :title="t('pages.groups.title')" :subtitle="t('pages.groups.subtitle')">
      <template #actions>
        <UiButton v-if="can('structure:write')" variant="ghost" @click="createFacultyOpen = true">
          {{ t('pages.groups.createFacultyButton') }}
        </UiButton>
        <UiButton v-if="can('groups:write')" variant="ghost" @click="importGroupsOpen = true">
          {{ t('pages.students.importButton') }}
        </UiButton>
        <UiButton v-if="can('groups:write')" @click="createGroupOpen = true">
          {{ t('pages.groups.createButton') }}
        </UiButton>
      </template>
    </UiPageHeader>
    <CreateFacultyDialog v-model:open="createFacultyOpen" />
    <CreateGroupDialog v-model:open="createGroupOpen" :default-faculty-id="effectiveFacultyId" />
    <ImportStudentsDialog v-model:open="importGroupsOpen" kind="groups" />
    <EditGroupDialog v-model:open="editGroupOpen" :group="editingGroup" />

    <section class="groups-page__panel">
      <div class="groups-page__toolbar">
        <UiSelect
          v-if="canPickFaculty"
          v-model="selectedFacultyId"
          :label="t('pages.groups.facultyFilterLabel')"
          :options="facultyOptions"
        />
        <UiSelect
          v-model="selectedCourseFilter"
          :label="t('pages.groups.courseFilterLabel')"
          :options="courseFilterOptions"
        />
        <UiTextField
          v-model="search"
          type="search"
          :label="t('common.search')"
          :placeholder="t('pages.groups.searchPlaceholder')"
        />
      </div>

      <div v-if="groups.isPending.value" class="groups-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="groups.isError.value" class="groups-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState v-else-if="filteredGroups.length === 0" :title="t('common.empty')" />
      <table v-else class="groups-page__table">
        <thead>
          <tr>
            <th class="groups-page__th">{{ t('pages.groups.colName') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colCourse') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colShift') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colStatus') }}</th>
            <th v-for="cf in activeCustomFields" :key="cf.id" class="groups-page__th">
              {{ cf.label }}
            </th>
            <th v-if="can('groups:write') || can('students:read')" class="groups-page__th">
              {{ t('pages.groups.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in filteredGroups" :key="g.id" class="groups-page__row">
            <td class="groups-page__td groups-page__td--strong">
              <RouterLink class="groups-page__link" :to="`/groups/${g.id}`">
                {{ g.name }}
              </RouterLink>
            </td>
            <td class="groups-page__td groups-page__td--num">
              <div class="groups-page__course-cell">
                <span>{{ `${String(g.course)} / ${String(g.effective_duration_years)}` }}</span>
                <UiStatus
                  v-if="g.status === 'active' && g.course >= g.effective_duration_years"
                  tone="wait"
                  :label="t('pages.groups.finalCourseBadge')"
                />
              </div>
            </td>
            <td class="groups-page__td">{{ t(`common.shifts.${g.shift}`) }}</td>
            <td class="groups-page__td">
              <UiStatus
                :tone="statusTone(g.status)"
                :label="t(`common.groupStatuses.${g.status}`)"
              />
            </td>
            <td v-for="cf in activeCustomFields" :key="cf.id" class="groups-page__td">
              {{
                formatCustomFieldValue(
                  cf,
                  g.custom_fields?.[cf.code],
                  t('common.yes'),
                  t('common.no'),
                )
              }}
            </td>
            <td v-if="can('groups:write') || can('students:read')" class="groups-page__td">
              <div class="groups-page__actions">
                <RouterLink
                  v-if="can('students:read')"
                  class="groups-page__open-link"
                  :to="`/groups/${g.id}`"
                >
                  {{ t('pages.groups.openStudents') }}
                </RouterLink>
                <UiButton v-if="can('groups:write')" size="sm" variant="ghost" @click="openEdit(g)">
                  {{ t('pages.groups.editButton') }}
                </UiButton>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.groups-page {
  max-width: 1120px;
}

.groups-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.groups-page__toolbar {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 220px), 1fr));
  gap: var(--space-3);
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.groups-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.groups-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.groups-page__th {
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

.groups-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.groups-page__row:last-child .groups-page__td {
  border-bottom: 0;
}

.groups-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.groups-page__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.groups-page__link:hover {
  text-decoration: underline;
}

.groups-page__td--num {
  font-variant-numeric: tabular-nums;
}

.groups-page__course-cell {
  display: inline-flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.groups-page__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.groups-page__open-link {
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
</style>
