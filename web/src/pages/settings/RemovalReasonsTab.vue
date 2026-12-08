<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import {
  useCreateStudentRemovalReasonMutation,
  useDeleteStudentRemovalReasonMutation,
  useStudentRemovalReasonsQuery,
  useUpdateStudentRemovalReasonMutation,
  type StudentRemovalReason,
} from '@/entities/settings';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiCheckbox,
  UiDialog,
  UiEmptyState,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeRemovalReason } = useLocalizer();

const reasonsQuery = useStudentRemovalReasonsQuery();
const createMut = useCreateStudentRemovalReasonMutation();
const updateMut = useUpdateStudentRemovalReasonMutation();
const deleteMut = useDeleteStudentRemovalReasonMutation();

const formOpen = ref(false);
const editingId = ref<string | null>(null);
const reasonName = ref('');
const requiresComment = ref(false);
const formError = ref('');

const deleteOpen = ref(false);
const deletingReason = ref<StudentRemovalReason | null>(null);
const actionError = ref('');

function openCreate(): void {
  editingId.value = null;
  reasonName.value = '';
  requiresComment.value = false;
  formError.value = '';
  formOpen.value = true;
}

function openEdit(r: StudentRemovalReason): void {
  editingId.value = r.id;
  reasonName.value = r.name;
  requiresComment.value = r.requires_comment;
  formError.value = '';
  formOpen.value = true;
}

function openDelete(r: StudentRemovalReason): void {
  actionError.value = '';
  deletingReason.value = r;
  deleteOpen.value = true;
}

function onSave(): void {
  const name = reasonName.value.trim();
  if (name.length < 2) return;
  formError.value = '';

  if (editingId.value) {
    updateMut.mutate(
      {
        id: editingId.value,
        body: {
          name,
          requires_comment: requiresComment.value,
        },
      },
      {
        onSuccess: () => {
          formOpen.value = false;
        },
        onError: () => {
          formError.value = t('common.loadError');
        },
      },
    );
    return;
  }

  createMut.mutate(
    {
      name,
      requires_comment: requiresComment.value,
    },
    {
      onSuccess: () => {
        reasonName.value = '';
        requiresComment.value = false;
        formOpen.value = false;
      },
      onError: () => {
        formError.value = t('common.loadError');
      },
    },
  );
}

function onConfirmDelete(): void {
  if (!deletingReason.value) return;
  deleteMut.mutate(deletingReason.value.id, {
    onSuccess: () => {
      deletingReason.value = null;
      deleteOpen.value = false;
    },
    onError: () => {
      deleteOpen.value = false;
      actionError.value = t('common.loadError');
    },
  });
}
</script>

<template>
  <section class="removal-reasons-tab">
    <div class="removal-reasons-tab__header">
      <p class="removal-reasons-tab__desc">{{ t('pages.settings.removalReasonsDesc') }}</p>
      <UiButton v-if="can('structure:write')" @click="openCreate">
        {{ t('pages.settings.addRemovalReason') }}
      </UiButton>
    </div>

    <div v-if="actionError" class="removal-reasons-tab__alert">
      <UiStatus tone="danger" :label="actionError" />
    </div>

    <div v-if="reasonsQuery.isPending.value" class="removal-reasons-tab__center">
      <UiSpinner />
    </div>
    <UiEmptyState
      v-else-if="!reasonsQuery.data.value || reasonsQuery.data.value.length === 0"
      :title="t('common.empty')"
    />
    <table v-else class="removal-reasons-tab__table">
      <thead>
        <tr>
          <th class="removal-reasons-tab__th">{{ t('pages.settings.colName') }}</th>
          <th class="removal-reasons-tab__th">{{ t('pages.settings.colCommentRequirement') }}</th>
          <th v-if="can('structure:write')" class="removal-reasons-tab__th">
            {{ t('pages.users.colActions') }}
          </th>
        </tr>
      </thead>
      <tbody>
        <tr v-for="r in reasonsQuery.data.value" :key="r.id" class="removal-reasons-tab__row">
          <td class="removal-reasons-tab__td removal-reasons-tab__td--strong">
            {{ localizeRemovalReason(r.name) }}
          </td>
          <td class="removal-reasons-tab__td">
            <UiStatus
              :tone="r.requires_comment ? 'wait' : 'neutral'"
              :label="
                r.requires_comment
                  ? t('pages.settings.commentRequiredBadge')
                  : t('pages.settings.commentOptionalBadge')
              "
            />
          </td>
          <td v-if="can('structure:write')" class="removal-reasons-tab__td">
            <div class="removal-reasons-tab__actions">
              <UiButton size="sm" variant="ghost" @click="openEdit(r)">
                {{ t('pages.groups.editButton') }}
              </UiButton>
              <UiButton size="sm" variant="danger" @click="openDelete(r)">
                {{ t('pages.settings.deletePermanentButton') }}
              </UiButton>
            </div>
          </td>
        </tr>
      </tbody>
    </table>

    <UiDialog
      v-model:open="formOpen"
      :title="
        editingId
          ? t('pages.settings.editRemovalReasonTitle')
          : t('pages.settings.addRemovalReason')
      "
    >
      <form class="removal-reasons-tab__form" @submit.prevent="onSave">
        <UiTextField
          v-model="reasonName"
          :label="t('pages.settings.removalReasonNameLabel')"
          :placeholder="t('pages.settings.removalReasonNamePlaceholder')"
        />
        <UiCheckbox
          v-model="requiresComment"
          :label="t('pages.settings.removalReasonRequiresComment')"
        />
        <UiStatus v-if="formError" tone="danger" :label="formError" />
      </form>
      <template #footer>
        <UiButton variant="ghost" @click="formOpen = false">{{ t('common.cancel') }}</UiButton>
        <UiButton
          :loading="createMut.isPending.value || updateMut.isPending.value"
          :disabled="reasonName.trim().length < 2"
          @click="onSave"
        >
          {{ editingId ? t('common.save') : t('common.create') }}
        </UiButton>
      </template>
    </UiDialog>

    <UiDialog v-model:open="deleteOpen" :title="t('pages.settings.deleteRemovalReasonTitle')">
      <p v-if="deletingReason" class="removal-reasons-tab__hint">
        {{
          t('pages.settings.deleteRemovalReasonConfirm', {
            name: localizeRemovalReason(deletingReason.name),
          })
        }}
      </p>
      <template #footer>
        <UiButton variant="ghost" @click="deleteOpen = false">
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
.removal-reasons-tab {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.removal-reasons-tab__header {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.removal-reasons-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.removal-reasons-tab__alert {
  padding: var(--space-3) var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.removal-reasons-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.removal-reasons-tab__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.removal-reasons-tab__th {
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

.removal-reasons-tab__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.removal-reasons-tab__row:last-child .removal-reasons-tab__td {
  border-bottom: 0;
}

.removal-reasons-tab__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.removal-reasons-tab__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
}

.removal-reasons-tab__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.removal-reasons-tab__hint {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}
</style>
