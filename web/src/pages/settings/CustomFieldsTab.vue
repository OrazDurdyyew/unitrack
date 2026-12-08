<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateCustomFieldMutation,
  useCustomFieldsQuery,
  useDeleteCustomFieldMutation,
  useUpdateCustomFieldMutation,
  type CreateCustomFieldRequest,
  type CustomField,
  type CustomFieldEntityType,
  type CustomFieldType,
} from '@/entities/settings';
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
const fieldsQuery = useCustomFieldsQuery(undefined, true);
const createMut = useCreateCustomFieldMutation();
const updateMut = useUpdateCustomFieldMutation();
const deleteMut = useDeleteCustomFieldMutation();

const dialogOpen = ref(false);
const entityType = ref<CustomFieldEntityType>('student');
const code = ref('');
const label = ref('');
const fieldType = ref<CustomFieldType>('text');
const isRequired = ref(false);
const formError = ref('');

const deleteDialogOpen = ref(false);
const deletingField = ref<CustomField | null>(null);
const actionError = ref('');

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

function fieldTypeLabel(ft: CustomFieldType): string {
  switch (ft) {
    case 'text':
      return t('pages.settings.typeText');
    case 'number':
      return t('pages.settings.typeNumber');
    case 'date':
      return t('pages.settings.typeDate');
    case 'boolean':
      return t('pages.settings.typeBoolean');
    case 'select':
      return t('pages.settings.typeSelect');
  }
}

function onCreate(): void {
  const trimmedLabel = label.value.trim();
  if (trimmedLabel.length < 1) return;
  formError.value = '';
  const trimmedCode = code.value.trim();
  const body: CreateCustomFieldRequest = {
    entity_type: entityType.value,
    label: trimmedLabel,
    field_type: fieldType.value,
    is_required: isRequired.value,
    ...(trimmedCode ? { code: trimmedCode } : {}),
  };
  createMut.mutate(body, {
    onSuccess: () => {
      code.value = '';
      label.value = '';
      isRequired.value = false;
      dialogOpen.value = false;
    },
    onError: () => {
      formError.value = t('common.loadError');
    },
  });
}

function toggleActive(f: CustomField): void {
  actionError.value = '';
  updateMut.mutate(
    { id: f.id, body: { is_active: !f.is_active } },
    {
      onError: () => {
        actionError.value = t('common.loadError');
      },
    },
  );
}

function openDelete(f: CustomField): void {
  actionError.value = '';
  deletingField.value = f;
  deleteDialogOpen.value = true;
}

function onConfirmDelete(): void {
  if (!deletingField.value) return;
  deleteMut.mutate(deletingField.value.id, {
    onSuccess: () => {
      deletingField.value = null;
      deleteDialogOpen.value = false;
    },
    onError: () => {
      deleteDialogOpen.value = false;
      actionError.value = t('common.loadError');
    },
  });
}
</script>

<template>
  <section class="cf-tab">
    <div class="cf-tab__header">
      <p class="cf-tab__desc">{{ t('pages.settings.customFieldsDesc') }}</p>
      <UiButton v-if="can('structure:write')" @click="dialogOpen = true">
        {{ t('pages.settings.addCustomField') }}
      </UiButton>
    </div>

    <div v-if="actionError" class="cf-tab__alert">
      <UiStatus tone="danger" :label="actionError" />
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
          <th v-if="can('structure:write')" class="cf-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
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
          <td class="cf-tab__td">{{ fieldTypeLabel(f.field_type) }}</td>
          <td class="cf-tab__td">
            <UiStatus
              :tone="f.is_active ? 'ok' : 'neutral'"
              :label="f.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td v-if="can('structure:write')" class="cf-tab__td">
            <div class="cf-tab__actions">
              <UiButton
                size="sm"
                variant="ghost"
                :disabled="updateMut.isPending.value"
                @click="toggleActive(f)"
              >
                {{ f.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="danger"
                :disabled="deleteMut.isPending.value"
                @click="openDelete(f)"
              >
                {{ t('pages.settings.deletePermanentButton') }}
              </UiButton>
            </div>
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
        <UiTextField v-model="code" :label="t('pages.settings.codeOptionalLabel')" />
        <UiSelect
          v-model="fieldType"
          :label="t('pages.settings.colFieldType')"
          :options="typeOptions"
        />
        <UiCheckbox v-model="isRequired" :label="t('pages.settings.isRequired')" />
        <UiStatus v-if="formError" tone="danger" :label="formError" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="dialogOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value"
          :disabled="label.trim().length < 1"
          @click="onCreate"
        >
          {{ t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="deleteDialogOpen" :title="t('pages.settings.deleteCustomFieldTitle')">
      <p v-if="deletingField" class="cf-tab__hint">
        {{ t('pages.settings.deleteCustomFieldConfirm', { name: deletingField.label }) }}
      </p>
      <template #footer>
        <UiButton variant="ghost" @click="deleteDialogOpen = false">
          {{ t('common.cancel') }}
        </UiButton>
        <UiButton variant="danger" :loading="deleteMut.isPending.value" @click="onConfirmDelete">
          {{ t('pages.settings.deletePermanentButton') }}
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

.cf-tab__alert {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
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

.cf-tab__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.cf-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.cf-tab__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
