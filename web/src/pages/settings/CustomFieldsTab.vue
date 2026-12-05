<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateCustomFieldMutation,
  useCustomFieldsQuery,
  useUpdateCustomFieldMutation,
  type CustomField,
  type CustomFieldEntityType,
  type CustomFieldType,
} from '@/entities/settings';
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
const fieldsQuery = useCustomFieldsQuery(undefined, true);
const createMut = useCreateCustomFieldMutation();
const updateMut = useUpdateCustomFieldMutation();

const dialogOpen = ref(false);
const entityType = ref<CustomFieldEntityType>('student');
const code = ref('');
const label = ref('');
const fieldType = ref<CustomFieldType>('text');
const isRequired = ref(false);

const entityOptions = computed(() => [
  { value: 'student', label: t('pages.settings.entityStudent') },
  { value: 'study_group', label: t('pages.settings.entityGroup') },
]);

const typeOptions = computed(() => [
  { value: 'text', label: t('pages.settings.typeText') },
  { value: 'number', label: t('pages.settings.typeNumber') },
  { value: 'date', label: t('pages.settings.typeDate') },
  { value: 'boolean', label: t('pages.settings.typeBoolean') },
]);

function onCreate(): void {
  if (code.value.trim().length < 2 || label.value.trim().length < 1) return;
  createMut.mutate(
    {
      entity_type: entityType.value,
      code: code.value.trim(),
      label: label.value.trim(),
      field_type: fieldType.value,
      is_required: isRequired.value,
    },
    {
      onSuccess: () => {
        code.value = '';
        label.value = '';
        isRequired.value = false;
        dialogOpen.value = false;
      },
    },
  );
}

function toggleActive(f: CustomField): void {
  updateMut.mutate({ id: f.id, body: { is_active: !f.is_active } });
}
</script>

<template>
  <section class="cf-tab">
    <div class="cf-tab__header">
      <p class="cf-tab__desc">{{ t('pages.settings.customFieldsDesc') }}</p>
      <UiButton @click="dialogOpen = true">{{ t('pages.settings.addCustomField') }}</UiButton>
    </div>

    <div v-if="fieldsQuery.isPending.value" class="cf-tab__center"><UiSpinner /></div>
    <UiEmptyState
      v-else-if="!fieldsQuery.data.value || fieldsQuery.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="cf-tab__table">
      <thead>
        <tr>
          <th class="cf-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="cf-tab__th">{{ t('pages.settings.colEntity') }}</th>
          <th class="cf-tab__th">{{ t('pages.settings.colFieldType') }}</th>
          <th class="cf-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th class="cf-tab__th">{{ t('pages.users.colActions') }}</th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="f in fieldsQuery.data.value" :key="f.id" class="cf-tab__row">
          <td class="cf-tab__td cf-tab__td--strong">{{ f.label }}</td>
          <td class="cf-tab__td">
            {{
              f.entity_type === 'student'
                ? t('pages.settings.entityStudent')
                : t('pages.settings.entityGroup')
            }}
          </td>
          <td class="cf-tab__td">{{ f.field_type }}</td>
          <td class="cf-tab__td">
            <UiStatus
              :tone="f.is_active ? 'ok' : 'neutral'"
              :label="f.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td class="cf-tab__td">
            <UiButton
              size="sm"
              :variant="f.is_active ? 'danger' : 'ghost'"
              :disabled="updateMut.isPending.value"
              @click="toggleActive(f)"
            >
              {{ f.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
            </UiButton>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog v-model:open="dialogOpen" :title="t('pages.settings.addCustomField')">
      <form class="cf-tab__form" @submit.prevent="onCreate">
        <UiSelect
          v-model="entityType"
          :label="t('pages.settings.colEntity')"
          :options="entityOptions"
        />
        <UiTextField v-model="label" :label="t('pages.settings.colName')" />
        <UiTextField v-model="code" :label="t('pages.settings.colCode')" />
        <UiSelect
          v-model="fieldType"
          :label="t('pages.settings.colFieldType')"
          :options="typeOptions"
        />
        <UiCheckbox v-model="isRequired" :label="t('pages.settings.isRequired')" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value"
          :disabled="code.trim().length < 2 || label.trim().length < 1"
          @click="onCreate"
        >
          {{ t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>
  </section>
</template>

<style scoped>
.cf-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.cf-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.cf-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.cf-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.cf-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.cf-tab__th {
  padding: var(--space-3) var(--space-4);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-align: left;
  text-transform: uppercase;
  background: var(--color-bg-default);
  border-bottom: 1px solid var(--color-line-default);
}

.cf-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.cf-tab__row:last-child .cf-tab__td {
  border-bottom: 0;
}

.cf-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.cf-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
