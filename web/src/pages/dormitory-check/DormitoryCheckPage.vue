<script setup lang="ts">
import { useQueries, useQueryClient } from '@tanstack/vue-query';
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRouter } from 'vue-router';

import {
  createReport,
  getReport,
  updateReportItems,
  useCreateReportMutation,
  useReportsPageQuery,
  useReportTypesQuery,
  type AttendanceState,
  type ReportItem,
  type ReportStatus,
  type UpdateReportItemPatch,
} from '@/entities/report';
import { useSessionStore } from '@/entities/session';
import { useInstitutionSettingsQuery, type DormitoryCheckMode } from '@/entities/settings';
import { useDormitoriesQuery, useFacultiesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { useStudentsPageQuery, type Student } from '@/entities/student';
import { MarkAbsenceDialog } from '@/features/mark-absence';
import { MoveDormitoryDialog } from '@/features/move-dormitory';
import { useAccess } from '@/shared/lib/access';
import { todayAshgabatISO } from '@/shared/lib/date';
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
const router = useRouter();
const qc = useQueryClient();
const session = useSessionStore();
const today = todayAshgabatISO();

const selectedDormId = ref('');
const search = ref('');
const viewMode = ref<DormitoryCheckMode>('by_group');
const manualModeSelected = ref(false);
const markError = ref('');
const busyStudentId = ref('');

const moveDialogOpen = ref(false);
const movingStudent = ref<Student | null>(null);

const absenceDialogOpen = ref(false);
const absenceTargetStudent = ref<Student | null>(null);

const institutionQuery = useInstitutionSettingsQuery();
const facultiesQuery = useFacultiesQuery();
const dormitories = useDormitoriesQuery();
const groups = useStudyGroupsQuery();
const reportTypes = useReportTypesQuery();
const createMut = useCreateReportMutation();

const dormReportType = computed(() =>
  (reportTypes.data.value ?? []).find((rt) => rt.dormitory_only && rt.is_active),
);

const reports = useReportsPageQuery(() => ({
  date_from: today,
  date_to: today,
  limit: 100,
  ...(dormReportType.value ? { report_type_id: dormReportType.value.id } : {}),
}));

const dormStudentsQuery = useStudentsPageQuery(() => ({
  lives_in_dormitory: true,
  limit: 100,
}));

const configuredMode = computed<DormitoryCheckMode>(() => {
  const userFacId = session.user?.faculty_id;
  if (userFacId) {
    const fac = (facultiesQuery.data.value ?? []).find((f) => f.id === userFacId);
    if (fac?.dormitory_check_mode === 'by_room' || fac?.dormitory_check_mode === 'by_group') {
      return fac.dormitory_check_mode;
    }
  }
  return institutionQuery.data.value?.dormitory_check_mode ?? 'by_group';
});

watch(
  configuredMode,
  (mode) => {
    if (!manualModeSelected.value) {
      viewMode.value = mode;
    }
  },
  { immediate: true },
);

function selectMode(mode: DormitoryCheckMode): void {
  manualModeSelected.value = true;
  viewMode.value = mode;
}

const dormitoryOptions = computed(() => [
  { value: '', label: t('common.all') },
  ...(dormitories.data.value ?? []).map((d) => ({ value: d.id, label: d.name })),
]);

const dormNameById = computed(() => {
  const m = new Map<string, string>();
  for (const d of dormitories.data.value ?? []) {
    m.set(d.id, d.name);
  }
  return m;
});

const groupNameById = computed(() => {
  const m = new Map<string, string>();
  for (const g of groups.data.value ?? []) {
    m.set(g.id, g.name);
  }
  return m;
});

const filteredStudents = computed(() => {
  const list = dormStudentsQuery.data.value?.items ?? [];
  const q = search.value.trim().toLowerCase();
  return list.filter((st) => {
    if (selectedDormId.value && st.dormitory_id !== selectedDormId.value) return false;
    if (!q) return true;
    const room = (st.dormitory_room ?? '').toLowerCase();
    const grp = (groupNameById.value.get(st.group_id) ?? '').toLowerCase();
    return st.full_name.toLowerCase().includes(q) || room.includes(q) || grp.includes(q);
  });
});

const todayDormReports = computed(() => {
  const rt = dormReportType.value;
  if (!rt) return [];
  return (reports.data.value?.items ?? []).filter(
    (r) => r.report_type_id === rt.id && r.report_date === today,
  );
});

const reportDetailQueries = useQueries({
  queries: computed(() =>
    todayDormReports.value.map((r) => ({
      queryKey: ['reports', 'detail', r.id] as const,
      queryFn: () => getReport(r.id),
      enabled: viewMode.value === 'by_room',
    })),
  ),
});

interface TodayStudentItem {
  reportId: string;
  item: ReportItem;
}

const todayItemByStudent = computed(() => {
  const m = new Map<string, TodayStudentItem>();
  for (const q of reportDetailQueries.value) {
    const detail = q.data;
    if (!detail) continue;
    for (const item of detail.items) {
      m.set(item.student_id, { reportId: detail.report.id, item });
    }
  }
  return m;
});

interface RoomCard {
  key: string;
  dormName: string;
  room: string;
  students: Student[];
}

const roomCards = computed<RoomCard[]>(() => {
  const map = new Map<string, RoomCard>();
  for (const st of filteredStudents.value) {
    const did = st.dormitory_id ?? '';
    const dName = (did ? dormNameById.value.get(did) : undefined) ?? '—';
    const room = (st.dormitory_room ?? '').trim();
    const key = `${did}::${room.toLowerCase()}`;
    const existing = map.get(key);
    if (existing) {
      existing.students.push(st);
    } else {
      map.set(key, { key, dormName: dName, room, students: [st] });
    }
  }
  return Array.from(map.values()).sort((a, b) => {
    const dCmp = a.dormName.localeCompare(b.dormName, undefined, { numeric: true });
    if (dCmp !== 0) return dCmp;
    if (!a.room && b.room) return 1;
    if (a.room && !b.room) return -1;
    return a.room.localeCompare(b.room, undefined, { numeric: true });
  });
});

const groupsWithDormStudents = computed(() => {
  const groupIds = new Set(filteredStudents.value.map((st) => st.group_id));
  const reportByGroup = new Map(todayDormReports.value.map((r) => [r.group_id, r]));
  return (groups.data.value ?? [])
    .filter((g) => g.status === 'active' && groupIds.has(g.id))
    .map((g) => ({
      group: g,
      studentsCount: filteredStudents.value.filter((st) => st.group_id === g.id).length,
      report: reportByGroup.get(g.id) ?? null,
    }));
});

const absenceDialogItem = computed<ReportItem | null>(() => {
  const st = absenceTargetStudent.value;
  if (!st) return null;
  const existing = todayItemByStudent.value.get(st.id)?.item;
  if (existing) return existing;
  return {
    id: '',
    student_id: st.id,
    student_name: st.full_name,
    is_group_leader: st.is_group_leader,
    state: 'unmarked',
    reason_id: null,
    reason_name: null,
    comment: null,
    document_provided: false,
  };
});

async function ensureGroupReportId(groupId: string): Promise<string> {
  const existing = todayDormReports.value.find((r) => r.group_id === groupId);
  if (existing) return existing.id;
  const rt = dormReportType.value;
  if (!rt) throw new Error('dorm_report_type_missing');
  try {
    const created = await createReport({
      report_type_id: rt.id,
      group_id: groupId,
      report_date: today,
    });
    return created.report.id;
  } catch (err) {
    const prefix = 'report_exists:';
    if (err instanceof Error && err.message.startsWith(prefix)) {
      return err.message.slice(prefix.length);
    }
    throw err;
  }
}

async function applyStudentMark(st: Student, patch: UpdateReportItemPatch): Promise<void> {
  markError.value = '';
  busyStudentId.value = st.id;
  try {
    const reportId = await ensureGroupReportId(st.group_id);
    await updateReportItems(reportId, [patch]);
    await qc.invalidateQueries({ queryKey: ['reports'] });
  } catch {
    markError.value = t('common.loadError');
  } finally {
    busyStudentId.value = '';
  }
}

function onMarkPresent(st: Student): void {
  void applyStudentMark(st, {
    student_id: st.id,
    state: 'present',
    reason_id: null,
    comment: null,
    document_provided: false,
  });
}

function openMarkAbsence(st: Student): void {
  absenceTargetStudent.value = st;
  absenceDialogOpen.value = true;
}

async function onSaveAbsence(patch: UpdateReportItemPatch): Promise<void> {
  const st = absenceTargetStudent.value;
  if (!st) return;
  await applyStudentMark(st, patch);
  absenceDialogOpen.value = false;
  absenceTargetStudent.value = null;
}

function openMoveStudent(st: Student): void {
  movingStudent.value = st;
  moveDialogOpen.value = true;
}

function studentMarkState(studentId: string): AttendanceState {
  return todayItemByStudent.value.get(studentId)?.item.state ?? 'unmarked';
}

function startCheckForGroup(groupId: string): void {
  const rt = dormReportType.value;
  if (!rt) return;
  createMut.mutate(
    {
      report_type_id: rt.id,
      group_id: groupId,
      report_date: today,
    },
    {
      onSuccess: (detail) => {
        void router.push(`/reports/${detail.report.id}`);
      },
      onError: (err) => {
        const prefix = 'report_exists:';
        if (err instanceof Error && err.message.startsWith(prefix)) {
          void router.push(`/reports/${err.message.slice(prefix.length)}`);
        }
      },
    },
  );
}

function statusTone(status: ReportStatus): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (status === 'approved') return 'ok';
  if (status === 'at_dean' || status === 'at_rectorate') return 'wait';
  if (status === 'returned') return 'danger';
  return 'neutral';
}
</script>

<template>
  <main class="dorm-check-page">
    <UiPageHeader
      :title="t('pages.dormitoryCheck.title')"
      :subtitle="t('pages.dormitoryCheck.subtitle', { date: today })"
    />

    <section class="dorm-check-page__controls">
      <div class="dorm-check-page__mode-switch">
        <button
          type="button"
          class="dorm-check-page__mode-btn"
          :class="{ 'dorm-check-page__mode-btn--active': viewMode === 'by_group' }"
          @click="selectMode('by_group')"
        >
          {{ t('pages.dormitoryCheck.modeByGroup') }}
        </button>
        <button
          type="button"
          class="dorm-check-page__mode-btn"
          :class="{ 'dorm-check-page__mode-btn--active': viewMode === 'by_room' }"
          @click="selectMode('by_room')"
        >
          {{ t('pages.dormitoryCheck.modeByRoom') }}
        </button>
        <span class="dorm-check-page__mode-hint">
          {{
            t('pages.dormitoryCheck.configuredModeHint', {
              mode:
                configuredMode === 'by_room'
                  ? t('pages.dormitoryCheck.modeByRoom')
                  : t('pages.dormitoryCheck.modeByGroup'),
            })
          }}
        </span>
      </div>

      <div class="dorm-check-page__toolbar">
        <UiSelect
          v-model="selectedDormId"
          :label="t('pages.dormitoryCheck.dormitoryFilter')"
          :options="dormitoryOptions"
        />
        <UiTextField
          v-model="search"
          type="search"
          :label="t('common.search')"
          :placeholder="t('pages.dormitoryCheck.searchPlaceholder')"
        />
      </div>
    </section>

    <UiStatus v-if="markError" tone="danger" :label="markError" />

    <template v-if="viewMode === 'by_group'">
      <section class="dorm-check-page__panel">
        <header class="dorm-check-page__panel-head">
          <h2 class="dorm-check-page__section-title">
            {{ t('pages.dormitoryCheck.todayGroupsTitle') }}
          </h2>
        </header>
        <div
          v-if="dormStudentsQuery.isPending.value || reports.isPending.value"
          class="dorm-check-page__state"
        >
          <UiSpinner />
        </div>
        <UiEmptyState
          v-else-if="groupsWithDormStudents.length === 0"
          :title="t('pages.dormitoryCheck.noGroups')"
        />
        <table v-else class="dorm-check-page__table">
          <thead>
            <tr>
              <th class="dorm-check-page__th">{{ t('pages.reports.colGroup') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.dormitoryCheck.residentsCount') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.reports.colStatus') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.users.colActions') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="row in groupsWithDormStudents"
              :key="row.group.id"
              class="dorm-check-page__row"
            >
              <td class="dorm-check-page__td dorm-check-page__td--strong">{{ row.group.name }}</td>
              <td class="dorm-check-page__td dorm-check-page__td--num">{{ row.studentsCount }}</td>
              <td class="dorm-check-page__td">
                <UiStatus
                  v-if="row.report"
                  :tone="statusTone(row.report.status)"
                  :label="t(`common.reportStatuses.${row.report.status}`)"
                />
                <UiStatus v-else tone="neutral" :label="t('pages.dormitoryCheck.notStarted')" />
              </td>
              <td class="dorm-check-page__td">
                <RouterLink
                  v-if="row.report"
                  class="dorm-check-page__link"
                  :to="`/reports/${row.report.id}`"
                >
                  {{ t('pages.dormitoryCheck.openReport') }}
                </RouterLink>
                <UiButton
                  v-else-if="can('reports:create') && dormReportType"
                  size="sm"
                  :loading="createMut.isPending.value"
                  @click="startCheckForGroup(row.group.id)"
                >
                  {{ t('pages.dormitoryCheck.startCheck') }}
                </UiButton>
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="dorm-check-page__panel">
        <header class="dorm-check-page__panel-head">
          <h2 class="dorm-check-page__section-title">
            {{ t('pages.dormitoryCheck.residentsTitle') }} ({{ filteredStudents.length }})
          </h2>
        </header>
        <UiEmptyState
          v-if="!dormStudentsQuery.isPending.value && filteredStudents.length === 0"
          :title="t('common.empty')"
        />
        <table v-else class="dorm-check-page__table">
          <thead>
            <tr>
              <th class="dorm-check-page__th">{{ t('pages.students.colName') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.students.groupLabel') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.students.dormitoryLabel') }}</th>
              <th class="dorm-check-page__th">{{ t('pages.students.dormitoryRoomLabel') }}</th>
              <th v-if="can('students:write')" class="dorm-check-page__th">
                {{ t('pages.users.colActions') }}
              </th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="st in filteredStudents" :key="st.id" class="dorm-check-page__row">
              <td class="dorm-check-page__td dorm-check-page__td--strong">
                <RouterLink class="dorm-check-page__link" :to="`/students/${st.id}`">
                  {{ st.full_name }}
                </RouterLink>
              </td>
              <td class="dorm-check-page__td">{{ groupNameById.get(st.group_id) ?? '—' }}</td>
              <td class="dorm-check-page__td">
                {{ (st.dormitory_id ? dormNameById.get(st.dormitory_id) : undefined) ?? '—' }}
              </td>
              <td class="dorm-check-page__td dorm-check-page__td--num">
                {{ st.dormitory_room ?? '—' }}
              </td>
              <td v-if="can('students:write')" class="dorm-check-page__td">
                <UiButton size="sm" variant="ghost" @click="openMoveStudent(st)">
                  {{ t('pages.dormitoryCheck.changeRoomButton') }}
                </UiButton>
              </td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>

    <template v-else>
      <section v-if="todayDormReports.length > 0" class="dorm-check-page__reports-strip">
        <span class="dorm-check-page__strip-label">
          {{ t('pages.dormitoryCheck.todayReportsStrip') }}
        </span>
        <div class="dorm-check-page__strip-links">
          <RouterLink
            v-for="r in todayDormReports"
            :key="r.id"
            class="dorm-check-page__report-pill"
            :to="`/reports/${r.id}`"
          >
            {{ groupNameById.get(r.group_id) ?? '—' }} ·
            {{ t(`common.reportStatuses.${r.status}`) }}
          </RouterLink>
        </div>
      </section>

      <div
        v-if="dormStudentsQuery.isPending.value || reports.isPending.value"
        class="dorm-check-page__state"
      >
        <UiSpinner />
      </div>
      <UiEmptyState
        v-else-if="roomCards.length === 0"
        :title="t('pages.dormitoryCheck.noGroups')"
      />
      <div v-else class="dorm-check-page__rooms-grid">
        <article v-for="card in roomCards" :key="card.key" class="dorm-check-page__room-card">
          <header class="dorm-check-page__room-head">
            <div>
              <h2 class="dorm-check-page__room-title">
                {{
                  card.room
                    ? t('pages.dormitoryCheck.roomLabel', { room: card.room })
                    : t('pages.dormitoryCheck.noRoom')
                }}
              </h2>
              <span class="dorm-check-page__room-sub">{{ card.dormName }}</span>
            </div>
            <UiStatus
              tone="neutral"
              :label="t('pages.dormitoryCheck.roomResidentsBadge', { count: card.students.length })"
            />
          </header>

          <ul class="dorm-check-page__room-list">
            <li v-for="st in card.students" :key="st.id" class="dorm-check-page__room-item">
              <div class="dorm-check-page__room-student">
                <RouterLink class="dorm-check-page__link" :to="`/students/${st.id}`">
                  {{ st.full_name }}
                </RouterLink>
                <span class="dorm-check-page__room-sub">
                  {{ groupNameById.get(st.group_id) ?? '—' }}
                </span>
              </div>

              <div class="dorm-check-page__room-actions">
                <div
                  v-if="can('reports:create') && dormReportType"
                  class="dorm-check-page__toggle"
                  role="group"
                >
                  <button
                    type="button"
                    class="dorm-check-page__seg"
                    :class="{
                      'dorm-check-page__seg--present': studentMarkState(st.id) === 'present',
                    }"
                    :disabled="busyStudentId === st.id"
                    @click="onMarkPresent(st)"
                  >
                    {{ t('pages.reportDetail.present') }}
                  </button>
                  <button
                    type="button"
                    class="dorm-check-page__seg"
                    :class="{
                      'dorm-check-page__seg--absent': studentMarkState(st.id) === 'absent',
                    }"
                    :disabled="busyStudentId === st.id"
                    @click="openMarkAbsence(st)"
                  >
                    {{ t('pages.reportDetail.absent') }}
                  </button>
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
            </li>
          </ul>
        </article>
      </div>
    </template>

    <MoveDormitoryDialog v-model:open="moveDialogOpen" :student="movingStudent" />
    <MarkAbsenceDialog
      v-model:open="absenceDialogOpen"
      :item="absenceDialogItem"
      :loading="Boolean(busyStudentId)"
      @save="onSaveAbsence"
    />
  </main>
</template>

<style scoped>
.dorm-check-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  max-width: 1120px;
}

.dorm-check-page__controls {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
}

.dorm-check-page__mode-switch {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.dorm-check-page__mode-btn {
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-full);
}

.dorm-check-page__mode-btn--active {
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-color: var(--color-green-600);
}

.dorm-check-page__mode-hint {
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}

.dorm-check-page__toolbar {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 240px), 1fr));
  gap: var(--space-3);
}

.dorm-check-page__reports-strip {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  padding: var(--space-3) var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
}

.dorm-check-page__strip-label {
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.dorm-check-page__strip-links {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}

.dorm-check-page__report-pill {
  padding: var(--space-1) var(--space-3);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
  background: var(--color-green-50);
  border-radius: var(--radius-full);
}

.dorm-check-page__rooms-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 340px), 1fr));
  gap: var(--space-4);
}

.dorm-check-page__room-card {
  overflow: hidden;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.dorm-check-page__room-head {
  display: flex;
  gap: var(--space-3);
  align-items: flex-start;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.dorm-check-page__room-title {
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
}

.dorm-check-page__room-sub {
  font-size: var(--font-size-xs);
  color: var(--color-ink-500);
}

.dorm-check-page__room-list {
  display: flex;
  flex-direction: column;
  padding: 0;
  margin: 0;
  list-style: none;
}

.dorm-check-page__room-item {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.dorm-check-page__room-item:last-child {
  border-bottom: 0;
}

.dorm-check-page__room-student {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  min-width: 0;
}

.dorm-check-page__room-actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.dorm-check-page__toggle {
  display: flex;
  overflow: hidden;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-strong);
  border-radius: var(--radius-sm);
}

.dorm-check-page__seg {
  min-width: 52px;
  height: 30px;
  padding: 0 var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  cursor: pointer;
  background: var(--color-surface-default);
  border: 0;
}

.dorm-check-page__seg--present {
  color: var(--color-surface-default);
  background: var(--color-green-600);
}

.dorm-check-page__seg--absent {
  color: var(--color-surface-default);
  background: var(--color-red-600);
}

.dorm-check-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.dorm-check-page__panel-head {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.dorm-check-page__section-title {
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
}

.dorm-check-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.dorm-check-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.dorm-check-page__th {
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

.dorm-check-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.dorm-check-page__row:last-child .dorm-check-page__td {
  border-bottom: 0;
}

.dorm-check-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.dorm-check-page__td--num {
  font-variant-numeric: tabular-nums;
}

.dorm-check-page__link {
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.dorm-check-page__link:hover {
  text-decoration: underline;
}
</style>
