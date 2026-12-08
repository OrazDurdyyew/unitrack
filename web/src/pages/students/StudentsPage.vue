<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { formatCustomFieldValue, useCustomFieldsQuery } from '@/entities/settings';
import { useFacultiesQuery, useStudyGroupsQuery } from '@/entities/structure';
import {
  useStudentsPageQuery,
  type ListStudentsParams,
  type Student,
  type StudentStatus,
} from '@/entities/student';
import { CreateStudentDialog } from '@/features/create-student';
import { DeleteStudentDialog } from '@/features/delete-student';
import { EditStudentDialog } from '@/features/edit-student';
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
const session = useSessionStore();
const { localizeFaculty } = useLocalizer();

const search = ref('');
const selectedFacultyId = ref('');
const selectedGroupId = ref('');
const selectedStatus = ref('');
const selectedDormitory = ref('');
const cursorStack = ref<(string | undefined)[]>([undefined]);
const currentCursor = computed(() => cursorStack.value[cursorStack.value.length - 1]);
const pageNumber = computed(() => cursorStack.value.length);

const createOpen = ref(false);
const importOpen = ref(false);
const editOpen = ref(false);
const editingStudent = ref<Student | null>(null);
const deleteOpen = ref(false);
const deletingStudent = ref<Student | null>(null);

const canPickFaculty = computed(() => !session.user?.faculty_id);
const effectiveFacultyId = computed<string | undefined>(() => {
  if (selectedFacultyId.value) return selectedFacultyId.value;
  return session.user?.faculty_id ?? undefined;
});

const faculties = useFacultiesQuery();
const groups = useStudyGroupsQuery(effectiveFacultyId);
const studentCustomFieldsQuery = useCustomFieldsQuery('student', false);
const activeCustomFields = computed(() =>
  (studentCustomFieldsQuery.data.value ?? []).filter((f) => f.is_active),
);

watch(selectedFacultyId, () => {
  selectedGroupId.value = '';
});

watch([search, selectedFacultyId, selectedGroupId, selectedStatus, selectedDormitory], () => {
  cursorStack.value = [undefined];
});

const queryParams = computed<ListStudentsParams>(() => {
  const p: ListStudentsParams = { limit: 25 };
  if (currentCursor.value) p.cursor = currentCursor.value;
  if (canPickFaculty.value && selectedFacultyId.value) p.faculty_id = selectedFacultyId.value;
  if (selectedGroupId.value) p.group_id = selectedGroupId.value;
  if (selectedStatus.value) p.status = selectedStatus.value as StudentStatus;
  if (selectedDormitory.value === 'yes') p.lives_in_dormitory = true;
  if (selectedDormitory.value === 'no') p.lives_in_dormitory = false;
  const q = search.value.trim();
  if (q) p.q = q;
  return p;
});

const studentsPage = useStudentsPageQuery(queryParams);
const studentItems = computed(() => studentsPage.data.value?.items ?? []);
const hasMore = computed(() => Boolean(studentsPage.data.value?.page.has_more));
const nextCursor = computed(() => studentsPage.data.value?.page.next_cursor ?? undefined);

const facultyOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
]);

const groupOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(groups.data.value ?? []).map((g) => ({ value: g.id, label: g.name })),
]);

const statusOptions = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'studying', label: t('common.studentStatuses.studying') },
  { value: 'academic_leave', label: t('common.studentStatuses.academic_leave') },
  { value: 'expelled', label: t('common.studentStatuses.expelled') },
  { value: 'graduated', label: t('common.studentStatuses.graduated') },
]);

const dormitoryOptions = computed(() => [
  { value: '', label: t('common.all') },
  { value: 'yes', label: t('pages.students.dormitoryOnly') },
  { value: 'no', label: t('pages.students.dormitoryNone') },
]);

function goNextPage(): void {
  if (hasMore.value && nextCursor.value) {
    cursorStack.value = [...cursorStack.value, nextCursor.value];
  }
}

function goPrevPage(): void {
  if (cursorStack.value.length > 1) {
    cursorStack.value = cursorStack.value.slice(0, -1);
  }
}

function openEdit(st: Student): void {
  editingStudent.value = st;
  editOpen.value = true;
}

function openDelete(st: Student): void {
  deletingStudent.value = st;
  deleteOpen.value = true;
}

function statusTone(status: string): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (status === 'studying') return 'ok';
  if (status === 'academic_leave') return 'wait';
  if (status === 'expelled') return 'danger';
  return 'neutral';
}
</script>

<template>
  <main class="students-page">
    <UiPageHeader :title="t('pages.students.title')" :subtitle="t('pages.students.subtitle')">
      <template #actions>
        <UiButton v-if="can('students:write')" variant="ghost" @click="importOpen = true">
          {{ t('pages.students.importButton') }}
        </UiButton>
        <UiButton v-if="can('students:write')" @click="createOpen = true">
          {{ t('pages.students.createButton') }}
        </UiButton>
      </template>
    </UiPageHeader>
    <CreateStudentDialog v-model:open="createOpen" />
    <ImportStudentsDialog v-model:open="importOpen" />
    <EditStudentDialog v-model:open="editOpen" :student="editingStudent" />
    <DeleteStudentDialog v-model:open="deleteOpen" :student="deletingStudent" />

    <section class="students-page__panel">
      <div class="students-page__toolbar">
        <UiTextField
          v-model="search"
          type="search"
          :label="t('common.search')"
          :placeholder="t('pages.students.searchPlaceholder')"
        />
        <UiSelect
          v-if="canPickFaculty"
          v-model="selectedFacultyId"
          :label="t('pages.students.facultyFilterLabel')"
          :options="facultyOptions"
        />
        <UiSelect
          v-model="selectedGroupId"
          :label="t('pages.students.groupLabel')"
          :options="groupOptions"
        />
        <UiSelect
          v-model="selectedStatus"
          :label="t('pages.students.statusLabel')"
          :options="statusOptions"
        />
        <UiSelect
          v-model="selectedDormitory"
          :label="t('pages.students.dormitoryFilterLabel')"
          :options="dormitoryOptions"
        />
      </div>

      <div v-if="studentsPage.isPending.value" class="students-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="studentsPage.isError.value" class="students-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState v-else-if="studentItems.length === 0" :title="t('common.empty')" />
      <table v-else class="students-page__table">
        <thead>
          <tr>
            <th class="students-page__th">{{ t('pages.students.colName') }}</th>
            <th class="students-page__th">{{ t('pages.students.colCard') }}</th>
            <th class="students-page__th">{{ t('pages.students.colLeader') }}</th>
            <th class="students-page__th">{{ t('pages.students.colStatus') }}</th>
            <th v-for="cf in activeCustomFields" :key="cf.id" class="students-page__th">
              {{ cf.label }}
            </th>
            <th v-if="can('students:write')" class="students-page__th">
              {{ t('pages.students.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="st in studentItems" :key="st.id" class="students-page__row">
            <td class="students-page__td students-page__td--strong">
              <RouterLink class="students-page__link" :to="`/students/${st.id}`">
                {{ st.full_name }}
              </RouterLink>
            </td>
            <td class="students-page__td students-page__td--num">{{ st.student_card_number }}</td>
            <td class="students-page__td">
              <span v-if="st.is_group_leader" class="students-page__leader">
                {{ t('pages.students.leaderBadge') }}
              </span>
            </td>
            <td class="students-page__td">
              <UiStatus
                :tone="statusTone(st.status)"
                :label="t(`common.studentStatuses.${st.status}`)"
              />
            </td>
            <td v-for="cf in activeCustomFields" :key="cf.id" class="students-page__td">
              {{
                formatCustomFieldValue(
                  cf,
                  st.custom_fields?.[cf.code],
                  t('common.yes'),
                  t('common.no'),
                )
              }}
            </td>
            <td v-if="can('students:write')" class="students-page__td">
              <div class="students-page__row-actions">
                <UiButton size="sm" variant="ghost" @click="openEdit(st)">
                  {{ t('pages.students.editButton') }}
                </UiButton>
                <UiButton size="sm" variant="danger" @click="openDelete(st)">
                  {{ t('pages.students.deleteButton') }}
                </UiButton>
              </div>
            </td>
          </tr>
        </tbody>
      </table>

      <footer v-if="pageNumber > 1 || hasMore" class="students-page__pagination">
        <UiButton size="sm" variant="ghost" :disabled="pageNumber <= 1" @click="goPrevPage">
          {{ t('common.prevPage') }}
        </UiButton>
        <span class="students-page__page-num">{{
          t('common.pageNumber', { page: pageNumber })
        }}</span>
        <UiButton size="sm" variant="ghost" :disabled="!hasMore" @click="goNextPage">
          {{ t('common.nextPage') }}
        </UiButton>
      </footer>
    </section>
  </main>
</template>

<style scoped>
.students-page {
  max-width: 1120px;
}

.students-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.students-page__toolbar {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 190px), 1fr));
  gap: var(--space-3);
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.students-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.students-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.students-page__th {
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

.students-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.students-page__row:last-child .students-page__td {
  border-bottom: 0;
}

.students-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.students-page__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.students-page__link:hover {
  text-decoration: underline;
}

.students-page__td--num {
  font-variant-numeric: tabular-nums;
}

.students-page__leader {
  display: inline-block;
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-radius: var(--radius-full);
}

.students-page__pagination {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: flex-end;
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-line-default);
}

.students-page__page-num {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.students-page__row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}
</style>
