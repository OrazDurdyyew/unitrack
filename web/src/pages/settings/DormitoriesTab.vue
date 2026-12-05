<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateDormitoryMutation,
  useDeleteDormitoryMutation,
  useDormitoriesQuery,
  useUpdateDormitoryMutation,
  type Dormitory,
} from '@/entities/structure';
import { useAccess } from '@/shared/lib/access';
import { UiButton, UiDialog, UiEmptyState, UiSpinner, UiStatus, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();

const dormitories = useDormitoriesQuery();
const createMut = useCreateDormitoryMutation();
const updateMut = useUpdateDormitoryMutation();
const deleteMut = useDeleteDormitoryMutation();

const dialogOpen = ref(false);
const editingId = ref<string | null>(null);
const dormName = ref('');
const formError = ref('');

const deleteDialogOpen = ref(false);
const deletingDorm = ref<Dormitory | null>(null);
const actionError = ref('');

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
          <th class="dorms-tab__th">{{ t('pages.settings.colStatus') }}</th>
          <th v-if="can('structure:write')" class="dorms-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="d in dormitories.data.value" :key="d.id" class="dorms-tab__row">
          <td class="dorms-tab__td dorms-tab__td--strong">{{ d.name }}</td>
          <td class="dorms-tab__td">
            <UiStatus
              :tone="d.is_active ? 'ok' : 'neutral'"
              :label="d.is_active ? t('common.active') : t('common.inactive')"
            />
          </td>
          <td v-if="can('structure:write')" class="dorms-tab__td">
            <div class="dorms-tab__actions">
              <UiButton size="sm" variant="ghost" @click="openEdit(d)">
                {{ t('pages.groups.editButton') }}
              </UiButton>
              <UiButton
                size="sm"
                variant="ghost"
                :disabled="updateMut.isPending.value"
                @click="toggleActive(d)"
              >
                {{ d.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
              </UiButton>
              <UiButton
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
</style>
