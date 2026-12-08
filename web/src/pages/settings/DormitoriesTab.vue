<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateDormitoryMutation,
  useDeleteDormitoryMutation,
  useDormitoriesQuery,
  useFacultiesQuery,
  useStudyGroupsQuery,
  useTransferDormitoryStudentsMutation,
  useUpdateDormitoryMutation,
  type Dormitory,
} from '@/entities/structure';
import {
  useAllStudentsQuery,
  useUpdateStudentMutation,
  type Student,
  type UpdateStudentRequest,
} from '@/entities/student';
import { ImportStudentsDialog } from '@/features/import-students';
import { MoveDormitoryDialog } from '@/features/move-dormitory';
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

const dormitories = useDormitoriesQuery();
const faculties = useFacultiesQuery();
const groups = useStudyGroupsQuery();
const createMut = useCreateDormitoryMutation();
const updateMut = useUpdateDormitoryMutation();
const deleteMut = useDeleteDormitoryMutation();
const transferMut = useTransferDormitoryStudentsMutation();
const updateStudentMut = useUpdateStudentMutation();

const dialogOpen = ref(false);
const editingId = ref<string | null>(null);
const dormName = ref('');
const formError = ref('');

const deleteDialogOpen = ref(false);
const deletingDorm = ref<Dormitory | null>(null);
const actionError = ref('');

const residentsDialogOpen = ref(false);
const activeDorm = ref<Dormitory | null>(null);
const residentSearch = ref('');
const targetDormId = ref('');
const clearRoomsOnTransfer = ref(false);
const transferMsg = ref('');

const assignPanelOpen = ref(false);
const assignFacultyId = ref('');
const assignGroupId = ref('');
const assignRoom = ref('');
const assignSearch = ref('');
const selectedStudentIds = ref<string[]>([]);
const assignSaving = ref(false);
const assignMsg = ref('');
const assignError = ref('');

const importDormOpen = ref(false);

const moveStudentOpen = ref(false);
const movingStudent = ref<Student | null>(null);

const dormStudentsQuery = useAllStudentsQuery(() => ({
  lives_in_dormitory: true,
}));

const groupStudentsQuery = useAllStudentsQuery(
  () => ({ group_id: assignGroupId.value }),
  () => residentsDialogOpen.value && assignPanelOpen.value && Boolean(assignGroupId.value),
);

const facultyNameById = computed(() => {
  const m = new Map<string, string>();
  for (const f of faculties.data.value ?? []) {
    m.set(f.id, f.name);
  }
  return m;
});

const groupById = computed(() => {
  const m = new Map<string, { name: string; facultyId: string }>();
  for (const g of groups.data.value ?? []) {
    m.set(g.id, { name: g.name, facultyId: g.faculty_id });
  }
  return m;
});

const dormNameById = computed(() => {
  const m = new Map<string, string>();
  for (const d of dormitories.data.value ?? []) {
    m.set(d.id, d.name);
  }
  return m;
});

const residentCountByDorm = computed(() => {
  const m = new Map<string, number>();
  for (const st of dormStudentsQuery.data.value ?? []) {
    if (st.dormitory_id) {
      m.set(st.dormitory_id, (m.get(st.dormitory_id) ?? 0) + 1);
    }
  }
  return m;
});

const activeDormResidents = computed(() => {
  const id = activeDorm.value?.id;
  if (!id) return [];
  const q = residentSearch.value.trim().toLowerCase();
  return (dormStudentsQuery.data.value ?? []).filter((st) => {
    if (st.dormitory_id !== id) return false;
    if (!q) return true;
    const grp = groupById.value.get(st.group_id)?.name ?? '';
    return (
      st.full_name.toLowerCase().includes(q) ||
      grp.toLowerCase().includes(q) ||
      (st.dormitory_room ?? '').toLowerCase().includes(q)
    );
  });
});

const assignFacultyOptions = computed(() => [
  { value: '', label: t('pages.settings.allFacultiesOption') },
  ...(faculties.data.value ?? []).map((f) => ({ value: f.id, label: f.name })),
]);

const assignGroupOptions = computed(() => {
  const facId = assignFacultyId.value;
  const list = (groups.data.value ?? []).filter((g) => !facId || g.faculty_id === facId);
  return [
    { value: '', label: t('pages.settings.selectGroupPlaceholder') },
    ...list.map((g) => ({ value: g.id, label: g.name })),
  ];
});

const filteredGroupStudents = computed(() => {
  const q = assignSearch.value.trim().toLowerCase();
  const list = groupStudentsQuery.data.value ?? [];
  if (!q) return list;
  return list.filter(
    (st) =>
      st.full_name.toLowerCase().includes(q) || st.student_card_number.toLowerCase().includes(q),
  );
});

const transferTargetOptions = computed(() => [
  { value: '', label: t('pages.settings.unassignAllOption') },
  ...(dormitories.data.value ?? [])
    .filter((d) => d.is_active && d.id !== activeDorm.value?.id)
    .map((d) => ({ value: d.id, label: d.name })),
]);

watch(assignFacultyId, (facId) => {
  if (!assignGroupId.value) return;
  const grp = groupById.value.get(assignGroupId.value);
  if (!grp || (facId && grp.facultyId !== facId)) {
    assignGroupId.value = '';
    selectedStudentIds.value = [];
  }
});

watch(assignGroupId, () => {
  selectedStudentIds.value = [];
});

function formatResidentMeta(st: Student): string {
  const grp = groupById.value.get(st.group_id);
  const facName = grp ? facultyNameById.value.get(grp.facultyId) : undefined;
  const grpLabel = grp?.name ?? '—';
  const roomLabel = st.dormitory_room
    ? t('pages.dormitoryCheck.roomLabel', { room: st.dormitory_room })
    : t('pages.dormitoryCheck.noRoom');
  return facName ? `${facName} · ${grpLabel} · ${roomLabel}` : `${grpLabel} · ${roomLabel}`;
}

function formatCurrentDormNote(st: Student): string {
  if (!st.dormitory_id) return '';
  const dName = dormNameById.value.get(st.dormitory_id) ?? '—';
  const rm = st.dormitory_room ? `, ${st.dormitory_room}` : '';
  return t('pages.settings.alreadyInDormLabel', { dorm: dName, room: rm });
}

function toggleStudentSelection(id: string, checked: boolean): void {
  if (checked) {
    if (!selectedStudentIds.value.includes(id)) {
      selectedStudentIds.value = [...selectedStudentIds.value, id];
    }
    return;
  }
  selectedStudentIds.value = selectedStudentIds.value.filter((x) => x !== id);
}

function selectAllFilteredStudents(): void {
  selectedStudentIds.value = filteredGroupStudents.value.map((st) => st.id);
}

function clearStudentSelection(): void {
  selectedStudentIds.value = [];
}

function openCreate(): void {
  editingId.value = null;
  dormName.value = '';
  formError.value = '';
  dialogOpen.value = true;
}

function openEdit(d: Dormitory): void {
  editingId.value = d.id;
  dormName.value = d.name;
  formError.value = '';
  dialogOpen.value = true;
}

function openResidents(d: Dormitory): void {
  activeDorm.value = d;
  residentSearch.value = '';
  targetDormId.value = '';
  clearRoomsOnTransfer.value = false;
  transferMsg.value = '';
  assignPanelOpen.value = false;
  assignFacultyId.value = '';
  assignGroupId.value = '';
  assignRoom.value = '';
  assignSearch.value = '';
  selectedStudentIds.value = [];
  assignMsg.value = '';
  assignError.value = '';
  residentsDialogOpen.value = true;
}

function openMoveStudent(st: Student): void {
  movingStudent.value = st;
  moveStudentOpen.value = true;
}

async function onAssignSelected(): Promise<void> {
  if (!activeDorm.value || selectedStudentIds.value.length === 0) return;
  assignSaving.value = true;
  assignMsg.value = '';
  assignError.value = '';
  try {
    const trimmedRoom = assignRoom.value.trim();
    const body: UpdateStudentRequest = {
      dormitory_id: activeDorm.value.id,
      ...(trimmedRoom ? { dormitory_room: trimmedRoom } : {}),
    };
    const ids = [...selectedStudentIds.value];
    for (let i = 0; i < ids.length; i += 10) {
      const batch = ids.slice(i, i + 10);
      await Promise.all(batch.map((id) => updateStudentMut.mutateAsync({ id, body })));
    }
    selectedStudentIds.value = [];
    assignMsg.value = t('pages.settings.assignDone', { count: ids.length });
  } catch {
    assignError.value = t('common.loadError');
  } finally {
    assignSaving.value = false;
  }
}

function onImportApplied(summary: { createdCount: number; updatedCount: number }): void {
  assignError.value = '';
  assignMsg.value = t('pages.settings.importDormDone', {
    created: summary.createdCount,
    updated: summary.updatedCount,
  });
}

function onTransferAll(): void {
  if (!activeDorm.value) return;
  transferMsg.value = '';
  actionError.value = '';
  transferMut.mutate(
    {
      id: activeDorm.value.id,
      body: {
        target_dormitory_id: targetDormId.value ? targetDormId.value : null,
        clear_room: clearRoomsOnTransfer.value,
      },
    },
    {
      onSuccess: (res) => {
        transferMsg.value = t('pages.settings.transferAllDone', { count: res.moved_count });
      },
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function onSave(): void {
  const name = dormName.value.trim();
  if (name.length < 2) return;
  formError.value = '';

  if (editingId.value) {
    updateMut.mutate(
      { id: editingId.value, body: { name } },
      {
        onSuccess: () => {
          dialogOpen.value = false;
        },
        onError: (err) => {
          formError.value =
            err instanceof Error && err.message.includes(':409')
              ? t('pages.settings.dormitoryDuplicate')
              : t('common.loadError');
        },
      },
    );
    return;
  }

  createMut.mutate(
    { name },
    {
      onSuccess: () => {
        dormName.value = '';
        dialogOpen.value = false;
      },
      onError: (err) => {
        formError.value =
          err instanceof Error && err.message.includes(':409')
            ? t('pages.settings.dormitoryDuplicate')
            : t('common.loadError');
      },
    },
  );
}

function toggleActive(d: Dormitory): void {
  actionError.value = '';
  updateMut.mutate(
    { id: d.id, body: { is_active: !d.is_active } },
    {
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function openDelete(d: Dormitory): void {
  actionError.value = '';
  deletingDorm.value = d;
  deleteDialogOpen.value = true;
}

function onConfirmDelete(): void {
  if (!deletingDorm.value) return;
  deleteMut.mutate(deletingDorm.value.id, {
    onSuccess: () => {
      deletingDorm.value = null;
      deleteDialogOpen.value = false;
    },
    onError: (err) => {
      deleteDialogOpen.value = false;
      actionError.value =
        err instanceof Error && err.message.includes(':409')
          ? t('pages.settings.dormitoryInUse')
          : t('common.loadError');
    },
  });
}
</script>

<template>
  <section class="dorms-tab">
    <div class="dorms-tab__header">
      <p class="dorms-tab__desc">{{ t('pages.settings.dormitoriesDesc') }}</p>
      <UiButton v-if="can('structure:write')" @click="openCreate">
        {{ t('pages.settings.addDormitory') }}
      </UiButton>
    </div>

    <div v-if="actionError" class="dorms-tab__alert">
      <UiStatus tone="danger" :label="actionError" />
    </div>

    <div v-if="dormitories.isPending.value" class="dorms-tab__center">
      <UiSpinner />
    </div>
    <UiEmptyState
      v-else-if="!dormitories.data.value || dormitories.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="dorms-tab__table">
      <thead>
        <tr>
          <th class="dorms-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="dorms-tab__th">{{ t('pages.dormitoryCheck.residentsCount') }}</th>
          <th class="dorms-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th v-if="can('structure:write') || can('students:read')" class="dorms-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="d in dormitories.data.value" :key="d.id" class="dorms-tab__row">
          <td class="dorms-tab__td dorms-tab__td--strong">{{ d.name }}</td>
          <td class="dorms-tab__td dorms-tab__td--num">
            {{ residentCountByDorm.get(d.id) ?? 0 }}
          </td>
          <td class="dorms-tab__td">
            <UiStatus
              :tone="d.is_active ? 'ok' : 'neutral'"
              :label="d.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td v-if="can('structure:write') || can('students:read')" class="dorms-tab__td">
            <div class="dorms-tab__actions">
              <UiButton
                v-if="can('students:read')"
                size="sm"
                variant="ghost"
                @click="openResidents(d)"
              >
                {{ t('pages.settings.dormResidentsButton') }}
              </UiButton>
              <UiButton
                v-if="can('structure:write')"
                size="sm"
                variant="ghost"
                @click="openEdit(d)"
              >
                {{ t('pages.groups.editButton') }}
              </UiButton>
              <UiButton
                v-if="can('structure:write')"
                size="sm"
                variant="ghost"
                :disabled="updateMut.isPending.value"
                @click="toggleActive(d)"
              >
                {{ d.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
              </UiButton>
              <UiButton
                v-if="can('structure:write')"
                size="sm"
                variant="ghost"
                :disabled="deleteMut.isPending.value"
                @click="openDelete(d)"
              >
                {{ t('pages.settings.deleteYearButton') }}
              </UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog
      v-model:open="residentsDialogOpen"
      wide
      :title="
        activeDorm
          ? `${t('pages.settings.dormResidentsTitle')} — ${activeDorm.name}`
          : t('pages.settings.dormResidentsTitle')
      "
    >
      <div class="dorms-tab__residents-body">
        <div v-if="can('students:write')" class="dorms-tab__residents-toolbar">
          <UiButton
            size="sm"
            :variant="assignPanelOpen ? 'ghost' : 'primary'"
            @click="assignPanelOpen = !assignPanelOpen"
          >
            {{ t('pages.settings.addResidentsButton') }}
          </UiButton>
          <UiButton size="sm" variant="ghost" @click="importDormOpen = true">
            {{ t('pages.settings.importDormResidentsButton') }}
          </UiButton>
        </div>

        <UiStatus v-if="assignMsg" tone="ok" :label="assignMsg" />
        <UiStatus v-if="assignError" tone="danger" :label="assignError" />

        <div v-if="assignPanelOpen && can('students:write')" class="dorms-tab__assign-box">
          <div class="dorms-tab__assign-grid">
            <UiSelect
              v-model="assignFacultyId"
              :label="t('pages.settings.assignFacultyLabel')"
              :options="assignFacultyOptions"
            />
            <UiSelect
              v-model="assignGroupId"
              :label="t('pages.settings.assignGroupLabel')"
              :options="assignGroupOptions"
            />
          </div>

          <div class="dorms-tab__assign-grid">
            <UiTextField
              v-model="assignRoom"
              :label="t('pages.settings.assignRoomLabel')"
              :placeholder="t('pages.settings.assignRoomPlaceholder')"
            />
            <UiTextField
              v-if="assignGroupId"
              v-model="assignSearch"
              :label="t('common.search')"
              :placeholder="t('pages.settings.assignSearchPlaceholder')"
            />
          </div>

          <template v-if="assignGroupId">
            <div v-if="groupStudentsQuery.isPending.value" class="dorms-tab__center">
              <UiSpinner />
            </div>
            <UiEmptyState
              v-else-if="filteredGroupStudents.length === 0"
              :title="t('common.empty')"
            />
            <template v-else>
              <div class="dorms-tab__select-actions">
                <UiButton size="sm" variant="ghost" @click="selectAllFilteredStudents">
                  {{ t('pages.settings.selectAllStudents') }}
                </UiButton>
                <UiButton
                  v-if="selectedStudentIds.length > 0"
                  size="sm"
                  variant="ghost"
                  @click="clearStudentSelection"
                >
                  {{ t('pages.settings.clearSelection') }}
                </UiButton>
              </div>
              <div class="dorms-tab__checklist">
                <div v-for="st in filteredGroupStudents" :key="st.id" class="dorms-tab__check-row">
                  <UiCheckbox
                    :model-value="selectedStudentIds.includes(st.id)"
                    :label="st.full_name"
                    @update:model-value="(val) => toggleStudentSelection(st.id, val)"
                  />
                  <span v-if="st.dormitory_id" class="dorms-tab__check-meta">
                    {{ formatCurrentDormNote(st) }}
                  </span>
                </div>
              </div>
              <div class="dorms-tab__transfer-actions">
                <UiButton
                  size="sm"
                  :loading="assignSaving"
                  :disabled="selectedStudentIds.length === 0"
                  @click="onAssignSelected"
                >
                  {{
                    t('pages.settings.assignSelectedButton', { count: selectedStudentIds.length })
                  }}
                </UiButton>
              </div>
            </template>
          </template>
        </div>

        <div
          v-if="can('students:write') && activeDormResidents.length > 0"
          class="dorms-tab__transfer-box"
        >
          <p class="dorms-tab__hint">{{ t('pages.settings.transferAllHint') }}</p>
          <UiSelect
            v-model="targetDormId"
            :label="t('pages.settings.transferTargetLabel')"
            :options="transferTargetOptions"
          />
          <UiCheckbox
            v-if="targetDormId"
            v-model="clearRoomsOnTransfer"
            :label="t('pages.settings.clearRoomsOnTransfer')"
          />
          <div class="dorms-tab__transfer-actions">
            <UiButton size="sm" :loading="transferMut.isPending.value" @click="onTransferAll">
              {{ t('pages.settings.transferAllButton') }}
            </UiButton>
          </div>
        </div>

        <UiStatus v-if="transferMsg" tone="ok" :label="transferMsg" />

        <UiTextField
          v-if="(dormStudentsQuery.data.value ?? []).some((s) => s.dormitory_id === activeDorm?.id)"
          v-model="residentSearch"
          :label="t('common.search')"
          :placeholder="t('pages.settings.residentSearchPlaceholder')"
        />

        <div v-if="dormStudentsQuery.isPending.value" class="dorms-tab__center">
          <UiSpinner />
        </div>
        <UiEmptyState v-else-if="activeDormResidents.length === 0" :title="t('common.empty')" />
        <div v-else class="dorms-tab__residents-list">
          <div v-for="st in activeDormResidents" :key="st.id" class="dorms-tab__resident-row">
            <div class="dorms-tab__resident-info">
              <strong>{{ st.full_name }}</strong>
              <span class="dorms-tab__resident-meta">
                {{ formatResidentMeta(st) }}
              </span>
            </div>
            <UiButton
              v-if="can('students:write')"
              size="sm"
              variant="ghost"
              @click="openMoveStudent(st)"
            >
              {{ t('pages.dormitoryCheck.changeRoomButton') }}
            </UiButton>
          </div>
        </div>
      </div>
      <template #footer>
        <UiButton variant="ghost" @click="residentsDialogOpen = false">
          {{ t('ui.close') }}
        </UiButton>
      </template>
    </UiDialog>

    <ImportStudentsDialog
      v-model:open="importDormOpen"
      kind="students"
      :default-dormitory-id="activeDorm?.id"
      :default-dormitory-name="activeDorm?.name"
      @applied="onImportApplied"
    />

    <MoveDormitoryDialog v-model:open="moveStudentOpen" :student="movingStudent" />

    <UiDialog
      v-model:open="dialogOpen"
      :title="editingId ? t('pages.settings.editDormitoryTitle') : t('pages.settings.addDormitory')"
    >
      <form class="dorms-tab__form" @submit.prevent="onSave">
        <UiTextField v-model="dormName" :label="t('pages.settings.dormitoryName')" />
        <UiStatus v-if="formError" tone="danger" :label="formError" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value || updateMut.isPending.value"
          :disabled="dormName.trim().length < 2"
          @click="onSave"
        >
          {{ editingId ? t('common.save') : t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="deleteDialogOpen" :title="t('pages.settings.deleteDormitoryTitle')">
      <p v-if="deletingDorm" class="dorms-tab__hint">
        {{ t('pages.settings.deleteDormitoryConfirm', { name: deletingDorm.name }) }}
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
  </section>
</template>

<style scoped>
.dorms-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.dorms-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.dorms-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.dorms-tab__alert {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.dorms-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.dorms-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.dorms-tab__th {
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

.dorms-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.dorms-tab__row:last-child .dorms-tab__td {
  border-bottom: 0;
}

.dorms-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.dorms-tab__td--num {
  font-variant-numeric: tabular-nums;
}

.dorms-tab__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.dorms-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.dorms-tab__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.dorms-tab__residents-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.dorms-tab__residents-toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.dorms-tab__assign-box {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.dorms-tab__assign-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(210px, 1fr));
  gap: var(--space-3);
}

.dorms-tab__select-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.dorms-tab__checklist {
  display: flex;
  flex-direction: column;
  max-height: 220px;
  overflow-y: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.dorms-tab__check-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-line-default);
}

.dorms-tab__check-row:last-child {
  border-bottom: 0;
}

.dorms-tab__check-meta {
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}

.dorms-tab__transfer-box {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.dorms-tab__transfer-actions {
  display: flex;
  justify-content: flex-end;
}

.dorms-tab__residents-list {
  display: flex;
  flex-direction: column;
  max-height: 320px;
  overflow-y: auto;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.dorms-tab__resident-row {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-2) var(--space-3);
  border-bottom: 1px solid var(--color-line-default);
}

.dorms-tab__resident-row:last-child {
  border-bottom: 0;
}

.dorms-tab__resident-info {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.dorms-tab__resident-meta {
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}
</style>
