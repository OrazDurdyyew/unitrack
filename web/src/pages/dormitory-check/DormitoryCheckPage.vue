<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRouter } from 'vue-router';

import {
  useCreateReportMutation,
  useReportsPageQuery,
  useReportTypesQuery,
  type ReportStatus,
} from '@/entities/report';
import { useDormitoriesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { useStudentsPageQuery } from '@/entities/student';
import { useAccess } from '@/shared/lib/access';
import { todayAshgabatISO } from '@/shared/lib/date';
import { UiButton, UiEmptyState, UiPageHeader, UiSelect, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const router = useRouter();
const today = todayAshgabatISO();

const selectedDormId = ref('');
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
  if (!selectedDormId.value) return list;
  return list.filter((st) => st.dormitory_id === selectedDormId.value);
});

const todayDormReports = computed(() => {
  const rt = dormReportType.value;
  if (!rt) return [];
  return (reports.data.value?.items ?? []).filter(
    (r) => r.report_type_id === rt.id && r.report_date === today,
  );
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

    <section class="dorm-check-page__toolbar">
      <div class="dorm-check-page__filter">
        <UiSelect
          v-model="selectedDormId"
          :label="t('pages.dormitoryCheck.dormitoryFilter')"
          :options="dormitoryOptions"
        />
      </div>
    </section>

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
          </tr>
        </thead>
        <tbody>
          <tr v-for="st in filteredStudents" :key="st.id" class="dorm-check-page__row">
            <td class="dorm-check-page__td dorm-check-page__td--strong">{{ st.full_name }}</td>
            <td class="dorm-check-page__td">{{ groupNameById.get(st.group_id) ?? '—' }}</td>
            <td class="dorm-check-page__td">
              {{ (st.dormitory_id ? dormNameById.get(st.dormitory_id) : undefined) ?? '—' }}
            </td>
            <td class="dorm-check-page__td dorm-check-page__td--num">
              {{ st.dormitory_room ?? '—' }}
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.dorm-check-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  max-width: 1120px;
}

.dorm-check-page__toolbar {
  display: flex;
  gap: var(--space-3);
}

.dorm-check-page__filter {
  width: 280px;
}

.dorm-check-page__panel {
  overflow: hidden;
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
