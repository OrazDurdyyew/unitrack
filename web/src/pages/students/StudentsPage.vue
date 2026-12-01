<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useStudentsQuery, type Student } from '@/entities/student';
import { CreateStudentDialog } from '@/features/create-student';
import { EditStudentDialog } from '@/features/edit-student';
import { ImportStudentsDialog } from '@/features/import-students';
import { useAccess } from '@/shared/lib/access';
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
const search = ref('');
const createOpen = ref(false);
const importOpen = ref(false);
const editOpen = ref(false);
const editingStudent = ref<Student | null>(null);
const students = useStudentsQuery(undefined, search);

function openEdit(st: Student): void {
  editingStudent.value = st;
  editOpen.value = true;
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

    <section class="students-page__panel">
      <div class="students-page__toolbar">
        <UiTextField
          v-model="search"
          type="search"
          :label="t('common.search')"
          :placeholder="t('pages.students.searchPlaceholder')"
        />
      </div>

      <div v-if="students.isPending.value" class="students-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="students.isError.value" class="students-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!students.data.value || students.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="students-page__table">
        <thead>
          <tr>
            <th class="students-page__th">{{ t('pages.students.colName') }}</th>
            <th class="students-page__th">{{ t('pages.students.colCard') }}</th>
            <th class="students-page__th">{{ t('pages.students.colLeader') }}</th>
            <th class="students-page__th">{{ t('pages.students.colStatus') }}</th>
            <th v-if="can('students:write')" class="students-page__th">
              {{ t('pages.students.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="st in students.data.value" :key="st.id" class="students-page__row">
            <td class="students-page__td students-page__td--strong">{{ st.full_name }}</td>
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
            <td v-if="can('students:write')" class="students-page__td">
              <UiButton size="sm" variant="ghost" @click="openEdit(st)">
                {{ t('pages.students.editButton') }}
              </UiButton>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.students-page {
  max-width: 1120px;
}

.students-page__panel {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.students-page__toolbar {
  max-width: 340px;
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
</style>
