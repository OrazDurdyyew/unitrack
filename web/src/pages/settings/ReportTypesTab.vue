<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateReportTypeMutation,
  useManageReportTypesQuery,
  useUpdateReportTypeMutation,
  type ManageReportType,
} from '@/entities/settings';
import { useFacultiesQuery } from '@/entities/structure';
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
const typesQuery = useManageReportTypesQuery(true);
const facultiesQuery = useFacultiesQuery();
const createMut = useCreateReportTypeMutation();
const updateMut = useUpdateReportTypeMutation();

const dialogOpen = ref(false);
const code = ref('');
const name = ref('');
const facultyId = ref('');
const dueTime = ref('');
const expectedDaily = ref(true);
const allowMultiple = ref(false);
const dormitoryOnly = ref(false);

const facultyOptions = computed(() => [
  { value: '', label: t('pages.settings.allFaculties') },
  ...(facultiesQuery.data.value ?? []).map((f) => ({ value: f.id, label: f.name })),
]);

function facultyLabel(fid: string | null | undefined): string {
  if (!fid) return t('pages.settings.allFaculties');
  return facultiesQuery.data.value?.find((f) => f.id === fid)?.name ?? fid;
}

function onCreate(): void {
  if (code.value.trim().length < 2 || name.value.trim().length < 2) return;
  createMut.mutate(
    {
      code: code.value.trim(),
      name: name.value.trim(),
      faculty_id: facultyId.value || null,
      due_time: dueTime.value.trim() || null,
      expected_daily: expectedDaily.value,
      allow_multiple_per_day: allowMultiple.value,
      dormitory_only: dormitoryOnly.value,
    },
    {
      onSuccess: () => {
        code.value = '';
        name.value = '';
        dueTime.value = '';
        facultyId.value = '';
        dialogOpen.value = false;
      },
    },
  );
}

function toggleActive(rt: ManageReportType): void {
  updateMut.mutate({ id: rt.id, body: { is_active: !rt.is_active } });
}
</script>

<template>
  <section class="rt-tab">
    <div class="rt-tab__header">
      <p class="rt-tab__desc">{{ t('pages.settings.reportTypesDesc') }}</p>
      <UiButton @click="dialogOpen = true">{{ t('pages.settings.addReportType') }}</UiButton>
    </div>

    <div v-if="typesQuery.isPending.value" class="rt-tab__center"><UiSpinner /></div>
    <UiEmptyState
      v-else-if="!typesQuery.data.value || typesQuery.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="rt-tab__table">
      <thead>
        <tr>
          <th class="rt-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="rt-tab__th">{{ t('pages.settings.colScope') }}</th>
          <th class="rt-tab__th">{{ t('pages.settings.colDueTime') }}</th>
          <th class="rt-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th class="rt-tab__th">{{ t('pages.users.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="rt in typesQuery.data.value" :key="rt.id" class="rt-tab__row">
          <td class="rt-tab__td rt-tab__td--strong">{{ rt.name }}</td>
          <td class="rt-tab__td">{{ facultyLabel(rt.faculty_id) }}</td>
          <td class="rt-tab__td">{{ rt.due_time || '—' }}</td>
          <td class="rt-tab__td">
            <UiStatus
              :tone="rt.is_active ? 'ok' : 'neutral'"
              :label="rt.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td class="rt-tab__td">
            <UiButton
              size="sm"
              :variant="rt.is_active ? 'danger' : 'ghost'"
              :disabled="updateMut.isPending.value"
              @click="toggleActive(rt)"
            >
              {{ rt.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
            </UiButton>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog v-model:open="dialogOpen" :title="t('pages.settings.addReportType')">
      <form class="rt-tab__form" @submit.prevent="onCreate">
        <UiTextField v-model="name" :label="t('pages.settings.colName')" />
        <UiTextField v-model="code" :label="t('pages.settings.colCode')" />
        <UiSelect
          v-model="facultyId"
          :label="t('pages.settings.colScope')"
          :options="facultyOptions"
        />
        <UiTextField
          v-model="dueTime"
          :label="t('pages.settings.colDueTime')"
          :placeholder="t('pages.settings.dueTimePlaceholder')"
        />
        <UiCheckbox v-model="expectedDaily" :label="t('pages.settings.expectedDaily')" />
        <UiCheckbox v-model="allowMultiple" :label="t('pages.settings.allowMultiple')" />
        <UiCheckbox v-model="dormitoryOnly" :label="t('pages.settings.dormitoryOnly')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value"
          :disabled="code.trim().length < 2 || name.trim().length < 2"
          @click="onCreate"
        >
          {{ t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>
  </section>
</template>

<style scoped>
.rt-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.rt-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.rt-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.rt-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.rt-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.rt-tab__th {
  padding: var(--space-3) var(--space-4);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.rt-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.rt-tab__row:last-child .rt-tab__td {
  border-bottom: 0;
}

.rt-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.rt-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
