<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute, useRouter } from 'vue-router';

import { CustomFieldsView } from '@/entities/settings';
import { useDormitoriesQuery, useStudyGroupsQuery } from '@/entities/structure';
import {
  useStudentAttendanceQuery,
  useStudentDetailQuery,
  useStudentGroupHistoryQuery,
} from '@/entities/student';
import { DeleteStudentDialog } from '@/features/delete-student';
import { EditStudentDialog } from '@/features/edit-student';
import { useAccess } from '@/shared/lib/access';
import { formatAshgabatDate } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiEmptyState, UiPageHeader, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeReason, localizeReportType } = useLocalizer();
const route = useRoute();
const router = useRouter();
const studentId = computed(() => String(route.params.id ?? ''));

const editOpen = ref(false);
const deleteOpen = ref(false);

const student = useStudentDetailQuery(studentId);
const history = useStudentGroupHistoryQuery(studentId);
const attendance = useStudentAttendanceQuery(studentId);
const groups = useStudyGroupsQuery();
const dormitories = useDormitoriesQuery();

const groupName = computed(() => {
  const st = student.data.value;
  if (!st) return '—';
  return (groups.data.value ?? []).find((g) => g.id === st.group_id)?.name ?? '—';
});

const dormLabel = computed(() => {
  const st = student.data.value;
  if (!st?.dormitory_id) return t('pages.students.dormitoryNone');
  const d = (dormitories.data.value ?? []).find((x) => x.id === st.dormitory_id);
  const name = d?.name ?? '—';
  return st.dormitory_room ? `${name} (${st.dormitory_room})` : name;
});

function stateTone(state: string): 'ok' | 'wait' | 'danger' | 'neutral' {
  if (state === 'present') return 'ok';
  if (state === 'absent') return 'danger';
  return 'neutral';
}
</script>

<template>
  <main class="student-detail-page">
    <div class="student-detail-page__back">
      <RouterLink class="student-detail-page__back-link" to="/students">
        {{ t('common.back') }}
      </RouterLink>
    </div>

    <div v-if="student.isPending.value" class="student-detail-page__state">
      <UiSpinner />
    </div>
    <div
      v-else-if="student.isError.value || !student.data.value"
      class="student-detail-page__state"
    >
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else>
      <UiPageHeader
        :title="student.data.value.full_name"
        :subtitle="`${t('pages.students.colCard')}: ${student.data.value.student_card_number}`"
      >
        <template #actions>
          <UiButton v-if="can('students:write')" variant="ghost" @click="editOpen = true">
            {{ t('pages.students.editButton') }}
          </UiButton>
          <UiButton v-if="can('students:write')" variant="danger" @click="deleteOpen = true">
            {{ t('pages.students.deleteButton') }}
          </UiButton>
        </template>
      </UiPageHeader>

      <EditStudentDialog v-model:open="editOpen" :student="student.data.value" />
      <DeleteStudentDialog
        v-model:open="deleteOpen"
        :student="student.data.value"
        @deleted="void router.push('/students')"
      />

      <section class="student-detail-page__meta">
        <div class="student-detail-page__meta-item">
          <span class="student-detail-page__label">{{ t('pages.students.groupLabel') }}</span>
          <strong>{{ groupName }}</strong>
        </div>
        <div class="student-detail-page__meta-item">
          <span class="student-detail-page__label">{{ t('pages.students.statusLabel') }}</span>
          <UiStatus
            :tone="student.data.value.status === 'studying' ? 'ok' : 'wait'"
            :label="t(`common.studentStatuses.${student.data.value.status}`)"
          />
        </div>
        <div class="student-detail-page__meta-item">
          <span class="student-detail-page__label">{{ t('pages.students.dormitoryLabel') }}</span>
          <strong>{{ dormLabel }}</strong>
        </div>
        <div class="student-detail-page__meta-item">
          <span class="student-detail-page__label">{{ t('pages.students.phoneLabel') }}</span>
          <strong>{{ student.data.value.phone || '—' }}</strong>
        </div>
        <CustomFieldsView entity-type="student" :values="student.data.value.custom_fields" />
      </section>

      <section class="student-detail-page__panel">
        <h2 class="student-detail-page__section-title">
          {{ t('pages.students.groupHistoryTitle') }}
        </h2>
        <div v-if="history.isPending.value" class="student-detail-page__state"><UiSpinner /></div>
        <UiEmptyState
          v-else-if="!history.data.value || history.data.value.length === 0"
          :title="t('common.empty')"
        />
        <table v-else class="student-detail-page__table">
          <thead>
            <tr>
              <th class="student-detail-page__th">{{ t('pages.students.groupLabel') }}</th>
              <th class="student-detail-page__th">{{ t('pages.analytics.dateFrom') }}</th>
              <th class="student-detail-page__th">{{ t('pages.analytics.dateTo') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="h in history.data.value" :key="h.id" class="student-detail-page__row">
              <td class="student-detail-page__td student-detail-page__td--strong">
                {{ h.group_name }}
              </td>
              <td class="student-detail-page__td student-detail-page__td--num">
                {{ formatAshgabatDate(h.from_date) }}
              </td>
              <td class="student-detail-page__td student-detail-page__td--num">
                {{
                  h.to_date ? formatAshgabatDate(h.to_date) : t('pages.students.currentGroupBadge')
                }}
              </td>
            </tr>
          </tbody>
        </table>
      </section>

      <section class="student-detail-page__panel">
        <h2 class="student-detail-page__section-title">
          {{ t('pages.students.attendanceHistoryTitle') }}
        </h2>
        <div v-if="attendance.isPending.value" class="student-detail-page__state">
          <UiSpinner />
        </div>
        <UiEmptyState
          v-else-if="!attendance.data.value || attendance.data.value.length === 0"
          :title="t('common.empty')"
        />
        <table v-else class="student-detail-page__table">
          <thead>
            <tr>
              <th class="student-detail-page__th">{{ t('pages.reports.colDate') }}</th>
              <th class="student-detail-page__th">{{ t('pages.reports.colType') }}</th>
              <th class="student-detail-page__th">{{ t('pages.reports.colStatus') }}</th>
              <th class="student-detail-page__th">{{ t('pages.reportDetail.reasonLabel') }}</th>
              <th class="student-detail-page__th">{{ t('pages.reportDetail.commentLabel') }}</th>
            </tr>
          </thead>
          <tbody>
            <tr
              v-for="a in attendance.data.value"
              :key="a.report_id"
              class="student-detail-page__row"
            >
              <td class="student-detail-page__td student-detail-page__td--num">
                <RouterLink class="student-detail-page__link" :to="`/reports/${a.report_id}`">
                  {{ formatAshgabatDate(a.report_date) }}
                </RouterLink>
              </td>
              <td class="student-detail-page__td">{{ localizeReportType(a.report_type_name) }}</td>
              <td class="student-detail-page__td">
                <UiStatus :tone="stateTone(a.state)" :label="t(`pages.reportDetail.${a.state}`)" />
              </td>
              <td class="student-detail-page__td">
                {{ a.reason_name ? localizeReason(a.reason_name) : '—' }}
              </td>
              <td class="student-detail-page__td">{{ a.comment || '—' }}</td>
            </tr>
          </tbody>
        </table>
      </section>
    </template>
  </main>
</template>

<style scoped>
.student-detail-page {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  max-width: 1120px;
}

.student-detail-page__back-link {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.student-detail-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-6);
}

.student-detail-page__meta {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 210px), 1fr));
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.student-detail-page__meta-item {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.student-detail-page__label {
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
  text-transform: uppercase;
  letter-spacing: 0.04em;
}

.student-detail-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.student-detail-page__section-title {
  padding: var(--space-3) var(--space-4);
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
  border-bottom: 1px solid var(--color-line-default);
}

.student-detail-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.student-detail-page__th {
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

.student-detail-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.student-detail-page__row:last-child .student-detail-page__td {
  border-bottom: 0;
}

.student-detail-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.student-detail-page__td--num {
  font-variant-numeric: tabular-nums;
}

.student-detail-page__link {
  font-weight: 600;
  color: var(--color-green-700);
  text-decoration: none;
}

.student-detail-page__link:hover {
  text-decoration: underline;
}
</style>
