<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useStudyGroupsQuery, type StudyGroup } from '@/entities/structure';
import { CreateFacultyDialog } from '@/features/create-faculty';
import { CreateGroupDialog } from '@/features/create-group';
import { EditGroupDialog } from '@/features/edit-group';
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
const createGroupOpen = ref(false);
const createFacultyOpen = ref(false);
const importGroupsOpen = ref(false);
const editGroupOpen = ref(false);
const editingGroup = ref<StudyGroup | null>(null);
const groups = useStudyGroupsQuery(undefined, search);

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
    <CreateGroupDialog v-model:open="createGroupOpen" />
    <ImportStudentsDialog v-model:open="importGroupsOpen" kind="groups" />
    <EditGroupDialog v-model:open="editGroupOpen" :group="editingGroup" />

    <section class="groups-page__panel">
      <div class="groups-page__toolbar">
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
      <UiEmptyState
        v-else-if="!groups.data.value || groups.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="groups-page__table">
        <thead>
          <tr>
            <th class="groups-page__th">{{ t('pages.groups.colName') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colCourse') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colShift') }}</th>
            <th class="groups-page__th">{{ t('pages.groups.colStatus') }}</th>
            <th v-if="can('groups:write')" class="groups-page__th">
              {{ t('pages.groups.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="g in groups.data.value" :key="g.id" class="groups-page__row">
            <td class="groups-page__td groups-page__td--strong">{{ g.name }}</td>
            <td class="groups-page__td groups-page__td--num">{{ g.course }}</td>
            <td class="groups-page__td">{{ t(`common.shifts.${g.shift}`) }}</td>
            <td class="groups-page__td">
              <UiStatus
                :tone="statusTone(g.status)"
                :label="t(`common.groupStatuses.${g.status}`)"
              />
            </td>
            <td v-if="can('groups:write')" class="groups-page__td">
              <UiButton size="sm" variant="ghost" @click="openEdit(g)">
                {{ t('pages.groups.editButton') }}
              </UiButton>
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
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.groups-page__toolbar {
  max-width: 340px;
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

.groups-page__td--num {
  font-variant-numeric: tabular-nums;
}
</style>
