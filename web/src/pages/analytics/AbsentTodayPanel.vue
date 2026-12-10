<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink } from 'vue-router';

import { exportAnalyticsXLSX, useAbsentTodayQuery } from '@/entities/analytics';
import { useSessionStore } from '@/entities/session';
import { useFacultiesQuery, useStudyGroupsQuery } from '@/entities/structure';
import { todayAshgabatISO } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiSelect, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const props = withDefaults(
  defineProps<{
    includeDrafts?: boolean;
  }>(),
  { includeDrafts: false },
);

const { t } = useI18n();
const session = useSessionStore();
const { localizeFaculty, localizeReason, localizeReportType } = useLocalizer();

const date = ref(todayAshgabatISO());
const selectedFacultyId = ref('');
const selectedGroupId = ref('');
const exporting = ref(false);

const faculties = useFacultiesQuery();
const effectiveFacultyId = computed(() => selectedFacultyId.value || undefined);
const groups = useStudyGroupsQuery(effectiveFacultyId);

watch(selectedFacultyId, () => {
  selectedGroupId.value = '';
});

const showFacultyFilter = computed(
  () =>
    session.user?.role === 'admin' ||
    session.user?.role === 'rector' ||
    session.user?.role === 'prorector' ||
    session.user?.role === 'rectorate_staff',
);

const facultyOptions = computed(() => [
  { value: '', label: t('pages.analytics.allFaculties') },
  ...(faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.name),
  })),
]);

const groupOptions = computed(() => [
  { value: '', label: t('pages.analytics.allGroups') },
  ...(groups.data.value ?? []).map((g) => ({
    value: g.id,
    label: g.name,
  })),
]);

const absentQuery = useAbsentTodayQuery(
  date,
  () => selectedFacultyId.value || undefined,
  () => selectedGroupId.value || undefined,
  () => props.includeDrafts,
);

async function onExportXLSX(): Promise<void> {
  exporting.value = true;
  try {
    const params: {
      kind: 'absent_today';
      dateTo: string;
      facultyId?: string;
      includeDrafts?: boolean;
    } = {
      kind: 'absent_today',
      dateTo: date.value,
      includeDrafts: props.includeDrafts,
    };
    if (selectedFacultyId.value) params.facultyId = selectedFacultyId.value;
    await exportAnalyticsXLSX(params);
  } finally {
    exporting.value = false;
  }
}
</script>

<template>
  <section class="absent-panel">
    <div class="absent-panel__toolbar">
      <UiTextField v-model="date" type="date" :label="t('pages.analytics.absentTodayDate')" />
      <UiSelect
        v-if="showFacultyFilter"
        v-model="selectedFacultyId"
        :label="t('pages.groups.facultyFilterLabel')"
        :options="facultyOptions"
      />
      <UiSelect
        v-model="selectedGroupId"
        :label="t('pages.analytics.colGroup')"
        :options="groupOptions"
      />
      <UiButton variant="ghost" :loading="exporting" @click="onExportXLSX">
        {{ t('pages.analytics.exportExcel') }}
      </UiButton>
    </div>

    <div class="absent-panel__card">
      <div v-if="absentQuery.isPending.value" class="absent-panel__state">
        <UiSpinner />
      </div>
      <div
        v-else-if="absentQuery.isError.value || !absentQuery.data.value"
        class="absent-panel__state"
      >
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="absentQuery.data.value.items.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="absent-panel__table">
        <thead>
          <tr>
            <th class="absent-panel__th">{{ t('pages.analytics.colStudent') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colGroup') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colFaculty') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colReportType') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colReason') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colDocument') }}</th>
            <th class="absent-panel__th">{{ t('pages.analytics.colComment') }}</th>
            <th class="absent-panel__th">{{ t('pages.reports.colStatus') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="(item, idx) in absentQuery.data.value.items"
            :key="`${item.report_id}-${item.student_id}-${String(idx)}`"
            class="absent-panel__row"
          >
            <td class="absent-panel__td absent-panel__td--strong">
              <RouterLink class="absent-panel__link" :to="`/students/${item.student_id}`">
                {{ item.full_name }}
              </RouterLink>
            </td>
            <td class="absent-panel__td">
              <RouterLink class="absent-panel__link" :to="`/groups/${item.group_id}`">
                {{ item.group_name }}
              </RouterLink>
            </td>
            <td class="absent-panel__td">{{ localizeFaculty(item.faculty_name) }}</td>
            <td class="absent-panel__td">{{ localizeReportType(item.report_type_name) }}</td>
            <td class="absent-panel__td">
              <UiStatus
                :tone="item.counts_as_absence ? 'danger' : 'wait'"
                :label="
                  item.reason_name
                    ? localizeReason(item.reason_name)
                    : item.counts_as_absence
                      ? t('pages.analytics.absentBadge')
                      : t('pages.analytics.lateBadge')
                "
              />
            </td>
            <td class="absent-panel__td">
              <UiStatus
                :tone="item.document_provided ? 'ok' : 'neutral'"
                :label="
                  item.document_provided ? t('pages.analytics.docYes') : t('pages.analytics.docNo')
                "
              />
            </td>
            <td class="absent-panel__td">{{ item.comment || '—' }}</td>
            <td class="absent-panel__td">
              <RouterLink class="absent-panel__link" :to="`/reports/${item.report_id}`">
                {{ t(`common.statuses.${item.report_status}`) }}
              </RouterLink>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.absent-panel {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.absent-panel__toolbar {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: flex-end;
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.absent-panel__card {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.absent-panel__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.absent-panel__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.absent-panel__th {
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

.absent-panel__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.absent-panel__row:last-child .absent-panel__td {
  border-bottom: 0;
}

.absent-panel__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.absent-panel__link {
  color: var(--color-green-700);
  text-decoration: none;
}

.absent-panel__link:hover {
  text-decoration: underline;
}
</style>
