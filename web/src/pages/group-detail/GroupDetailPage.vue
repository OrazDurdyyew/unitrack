<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute } from 'vue-router';

import { CustomFieldsView } from '@/entities/settings';
import {
  useFacultiesQuery,
  useStudyGroupNameHistoryQuery,
  useStudyGroupQuery,
} from '@/entities/structure';
import { useStudentsPageQuery, type ListStudentsParams, type Student } from '@/entities/student';
import { useUsersQuery } from '@/entities/user';
import { CreateStudentDialog } from '@/features/create-student';
import { DeleteStudentDialog } from '@/features/delete-student';
import { EditGroupDialog } from '@/features/edit-group';
import { EditStudentDialog } from '@/features/edit-student';
import { ImportStudentsDialog } from '@/features/import-students';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiEmptyState,
  UiPageHeader,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty, localizeUserName } = useLocalizer();
const route = useRoute();
const groupId = computed(() => String(route.params.id ?? ''));

const group = useStudyGroupQuery(groupId);
const nameHistory = useStudyGroupNameHistoryQuery(groupId);
const faculties = useFacultiesQuery();
const users = useUsersQuery(undefined, () => can('users:read'));

const search = ref('');
const cursorStack = ref<(string | undefined)[]>([undefined]);
const currentCursor = computed(() => cursorStack.value[cursorStack.value.length - 1]);
const pageNumber = computed(() => cursorStack.value.length);

const createStudentOpen = ref(false);
const importStudentsOpen = ref(false);
const editGroupOpen = ref(false);
const editStudentOpen = ref(false);
const editingStudent = ref<Student | null>(null);
const deleteStudentOpen = ref(false);
const deletingStudent = ref<Student | null>(null);

watch([groupId, search], () => {
  cursorStack.value = [undefined];
});

const queryParams = computed<ListStudentsParams>(() => {
  const p: ListStudentsParams = { group_id: groupId.value, limit: 50 };
  if (currentCursor.value) p.cursor = currentCursor.value;
  const q = search.value.trim();
  if (q) p.q = q;
  return p;
});

const studentsPage = useStudentsPageQuery(queryParams);
const studentItems = computed(() => studentsPage.data.value?.items ?? []);
const hasMore = computed(() => Boolean(studentsPage.data.value?.page.has_more));
const nextCursor = computed(() => studentsPage.data.value?.page.next_cursor ?? undefined);

const facultyName = computed(() => {
  const g = group.data.value;
  if (!g) return '—';
  const fac = (faculties.data.value ?? []).find((f) => f.id === g.faculty_id);
  return fac ? localizeFaculty(fac.name) : '—';
});

const curatorLabel = computed(() => {
  const g = group.data.value;
  if (!g?.curator_id) return t('pages.groups.curatorNone');
  const cu = (users.data.value ?? []).find((u) => u.id === g.curator_id);
  return cu ? localizeUserName(cu.full_name, cu.username) : '—';
});

const backTarget = computed(() => {
  const fid = group.data.value?.faculty_id;
  return fid ? { name: 'groups', query: { faculty_id: fid } } : { name: 'groups' };
});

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

function openEditStudent(st: Student): void {
  editingStudent.value = st;
  editStudentOpen.value = true;
}

function openDeleteStudent(st: Student): void {
  deletingStudent.value = st;
  deleteStudentOpen.value = true;
}

function groupStatusTone(status: string): 'ok' | 'neutral' | 'wait' {
  if (status === 'active') return 'ok';
  if (status === 'graduated') return 'wait';
  return 'neutral';
}

function studentStatusTone(status: string): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (status === 'studying') return 'ok';
  if (status === 'academic_leave') return 'wait';
  if (status === 'expelled') return 'danger';
  return 'neutral';
}
</script>

<template>
  <main class="group-detail-page">
    <div class="group-detail-page__back">
      <RouterLink class="group-detail-page__back-link" :to="backTarget">
        {{ t('common.back') }}
      </RouterLink>
    </div>

    <div v-if="group.isPending.value" class="group-detail-page__state">
      <UiSpinner />
    </div>
    <div v-else-if="group.isError.value || !group.data.value" class="group-detail-page__state">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else>
      <UiPageHeader :title="group.data.value.name" :subtitle="facultyName">
        <template #actions>
          <UiButton v-if="can('groups:write')" variant="ghost" @click="editGroupOpen = true">
            {{ t('pages.groups.editButton') }}
          </UiButton>
          <UiButton v-if="can('students:write')" variant="ghost" @click="importStudentsOpen = true">
            {{ t('pages.groups.importExcelWord') }}
          </UiButton>
          <UiButton v-if="can('students:write')" @click="createStudentOpen = true">
            {{ t('pages.students.createButton') }}
          </UiButton>
        </template>
      </UiPageHeader>

      <EditGroupDialog v-model:open="editGroupOpen" :group="group.data.value" />
      <CreateStudentDialog v-model:open="createStudentOpen" :default-group-id="groupId" />
      <ImportStudentsDialog
        v-model:open="importStudentsOpen"
        kind="students"
        :default-group-id="groupId"
        :default-group-name="group.data.value.name"
      />
      <EditStudentDialog v-model:open="editStudentOpen" :student="editingStudent" />
      <DeleteStudentDialog v-model:open="deleteStudentOpen" :student="deletingStudent" />

      <section class="group-detail-page__meta">
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.facultyLabel') }}</span>
          <strong>{{ facultyName }}</strong>
        </div>
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.colCourse') }}</span>
          <strong>
            {{
              `${String(group.data.value.course)} / ${String(group.data.value.effective_duration_years)} (${String(group.data.value.admission_year)})`
            }}
          </strong>
        </div>
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.durationLabel') }}</span>
          <strong>
            {{
              group.data.value.duration_years
                ? t('pages.settings.durationYearsValue', { years: group.data.value.duration_years })
                : t('pages.groups.durationInherited', {
                    years: group.data.value.effective_duration_years,
                  })
            }}
          </strong>
        </div>
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.colShift') }}</span>
          <strong>{{ t(`common.shifts.${group.data.value.shift}`) }}</strong>
        </div>
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.curatorLabel') }}</span>
          <strong>{{ curatorLabel }}</strong>
        </div>
        <div class="group-detail-page__meta-item">
          <span class="group-detail-page__label">{{ t('pages.groups.colStatus') }}</span>
          <UiStatus
            :tone="groupStatusTone(group.data.value.status)"
            :label="t(`common.groupStatuses.${group.data.value.status}`)"
          />
        </div>
        <CustomFieldsView entity-type="study_group" :values="group.data.value.custom_fields" />
      </section>

      <section
        v-if="nameHistory.data.value && nameHistory.data.value.length > 0"
        class="group-detail-page__history"
      >
        <h2 class="group-detail-page__section-title">
          {{ t('pages.groups.nameHistoryTitle') }}
        </h2>
        <div class="group-detail-page__history-list">
          <div
            v-for="entry in nameHistory.data.value"
            :key="entry.id"
            class="group-detail-page__history-item"
          >
            <strong>{{ entry.name }}</strong>
            <span class="group-detail-page__history-dates">
              {{ entry.from_date }} — {{ entry.to_date ?? t('pages.groups.nameHistoryCurrent') }}
            </span>
          </div>
        </div>
      </section>

      <section v-if="can('students:read')" class="group-detail-page__panel">
        <div class="group-detail-page__toolbar">
          <h2 class="group-detail-page__section-title">
            {{ t('pages.groups.studentsTitle') }}
          </h2>
          <div class="group-detail-page__search">
            <UiTextField
              v-model="search"
              type="search"
              :label="t('common.search')"
              :placeholder="t('pages.students.searchPlaceholder')"
            />
          </div>
        </div>

        <div v-if="studentsPage.isPending.value" class="group-detail-page__state">
          <UiSpinner />
        </div>
        <div v-else-if="studentsPage.isError.value" class="group-detail-page__state">
          <UiStatus tone="danger" :label="t('common.loadError')" />
        </div>
        <UiEmptyState v-else-if="studentItems.length === 0" :title="t('common.empty')" />
        <table v-else class="group-detail-page__table">
          <thead>
            <tr>
              <th class="group-detail-page__th">{{ t('pages.students.colName') }}</th>
              <th class="group-detail-page__th">{{ t('pages.students.colCard') }}</th>
              <th class="group-detail-page__th">{{ t('pages.students.colLeader') }}</th>
              <th class="group-detail-page__th">{{ t('pages.students.colStatus') }}</th>
              <th v-if="can('students:write')" class="group-detail-page__th">
                {{ t('pages.students.colActions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="st in studentItems" :key="st.id" class="group-detail-page__row">
              <td class="group-detail-page__td group-detail-page__td--strong">
                <RouterLink class="group-detail-page__link" :to="`/students/${st.id}`">
                  {{ st.full_name }}
                </RouterLink>
              </td>
              <td class="group-detail-page__td group-detail-page__td--num">
                {{ st.student_card_number }}
              </td>
              <td class="group-detail-page__td">
                <span v-if="st.is_group_leader" class="group-detail-page__leader">
                  {{ t('pages.students.leaderBadge') }}
                </span>
              </td>
              <td class="group-detail-page__td">
                <UiStatus
                  :tone="studentStatusTone(st.status)"
                  :label="t(`common.studentStatuses.${st.status}`)"
                />
              </td>
              <td v-if="can('students:write')" class="group-detail-page__td">
                <div class="group-detail-page__row-actions">
                  <UiButton size="sm" variant="ghost" @click="openEditStudent(st)">
                    {{ t('pages.students.editButton') }}
                  </UiButton>
                  <UiButton size="sm" variant="danger" @click="openDeleteStudent(st)">
                    {{ t('pages.students.deleteButton') }}
                  </UiButton>
                </div>
              </td>
            </tr>
          </tbody>
        </table>

        <footer v-if="pageNumber > 1 || hasMore" class="group-detail-page__pagination">
          <UiButton size="sm" variant="ghost" :disabled="pageNumber <= 1" @click="goPrevPage">
            {{ t('common.prevPage') }}
          </UiButton>
          <span class="group-detail-page__page-num">{{
            t('common.pageNumber', { page: pageNumber })
          }}</span>
          <UiButton size="sm" variant="ghost" :disabled="!hasMore" @click="goNextPage">
            {{ t('common.nextPage') }}
          </UiButton>
        </footer>
      </section>
    </template>
  </main>
</template>

<style scoped>
.group-detail-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  max-width: 1120px;
}

.group-detail-page__back-link {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.group-detail-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.group-detail-page__meta {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 180px), 1fr));
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.group-detail-page__meta-item {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.group-detail-page__label {
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.group-detail-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.group-detail-page__toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: flex-end;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.group-detail-page__section-title {
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
}

.group-detail-page__search {
  width: 100%;
  max-width: 320px;
}

.group-detail-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.group-detail-page__th {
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

.group-detail-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.group-detail-page__row:last-child .group-detail-page__td {
  border-bottom: 0;
}

.group-detail-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.group-detail-page__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.group-detail-page__link:hover {
  text-decoration: underline;
}

.group-detail-page__td--num {
  font-variant-numeric: tabular-nums;
}

.group-detail-page__leader {
  display: inline-block;
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-radius: var(--radius-full);
}

.group-detail-page__pagination {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  justify-content: flex-end;
  padding: var(--space-3) var(--space-4);
  border-top: 1px solid var(--color-line-default);
}

.group-detail-page__page-num {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.group-detail-page__history {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.group-detail-page__history-list {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
}

.group-detail-page__history-item {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-sm);
  color: var(--color-ink-900);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.group-detail-page__history-dates {
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.group-detail-page__row-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}
</style>
