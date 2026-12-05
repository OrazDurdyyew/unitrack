<script setup lang="ts">
import { ref } from 'vue';
import { useI18n } from 'vue-i18n';

import { useSessionStore } from '@/entities/session';
import { useUpdateUserMutation, useUsersQuery, type User } from '@/entities/user';
import { CreateUserDialog } from '@/features/create-user';
import { EditUserDialog, HandoverUserDialog } from '@/features/handover-user';
import { ImportStudentsDialog } from '@/features/import-students';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import {
  UiButton,
  UiEmptyState,
  UiPageHeader,
  UiSpinner,
  UiStatus,
  UiTextField,
} from '@/shared/ui';

const { t } = useI18n();
const { can } = useAccess();
const { localizeUserName } = useLocalizer();
const session = useSessionStore();
const search = ref('');
const createOpen = ref(false);
const importUsersOpen = ref(false);
const editOpen = ref(false);
const editTarget = ref<User | null>(null);
const handoverOpen = ref(false);
const handoverTarget = ref<User | null>(null);
const users = useUsersQuery(search);
const updateMut = useUpdateUserMutation();

function openEdit(u: User): void {
  editTarget.value = u;
  editOpen.value = true;
}

function canEditUser(u: User): boolean {
  if (u.role === 'admin') return can('admins:manage');
  return can('users:write');
}

function openHandover(u: User): void {
  handoverTarget.value = u;
  handoverOpen.value = true;
}

function canToggleAdmin(u: User): boolean {
  return can('admins:manage') && u.id !== session.user?.id && u.faculty_id === null;
}

function canToggleActive(u: User): boolean {
  if (u.id === session.user?.id) return false;
  if (u.role === 'admin') return can('admins:manage');
  return can('users:write');
}

function toggleAdminRole(u: User): void {
  const nextRole = u.role === 'admin' ? 'rectorate_staff' : 'admin';
  updateMut.mutate({ id: u.id, body: { role: nextRole } });
}

function toggleActive(u: User): void {
  updateMut.mutate({ id: u.id, body: { is_active: !u.is_active } });
}
</script>

<template>
  <main class="users-page">
    <UiPageHeader :title="t('pages.users.title')" :subtitle="t('pages.users.subtitle')">
      <template #actions>
        <UiButton v-if="can('users:write')" variant="ghost" @click="importUsersOpen = true">
          {{ t('pages.students.importButton') }}
        </UiButton>
        <UiButton v-if="can('users:write')" @click="createOpen = true">
          {{ t('pages.users.createButton') }}
        </UiButton>
      </template>
    </UiPageHeader>
    <CreateUserDialog v-model:open="createOpen" />
    <ImportStudentsDialog v-model:open="importUsersOpen" kind="users" />
    <EditUserDialog v-model:open="editOpen" :user="editTarget" />
    <HandoverUserDialog v-model:open="handoverOpen" :user="handoverTarget" />

    <section class="users-page__panel">
      <div class="users-page__toolbar">
        <UiTextField
          v-model="search"
          type="search"
          :label="t('common.search')"
          :placeholder="t('pages.users.searchPlaceholder')"
        />
      </div>

      <div v-if="users.isPending.value" class="users-page__state">
        <UiSpinner />
      </div>
      <div v-else-if="users.isError.value" class="users-page__state">
        <UiStatus tone="danger" :label="t('common.loadError')" />
      </div>
      <UiEmptyState
        v-else-if="!users.data.value || users.data.value.length === 0"
        :title="t('common.empty')"
      />
      <table v-else class="users-page__table">
        <thead>
          <tr>
            <th class="users-page__th">{{ t('pages.users.colName') }}</th>
            <th class="users-page__th">{{ t('pages.users.colUsername') }}</th>
            <th class="users-page__th">{{ t('pages.users.colRole') }}</th>
            <th class="users-page__th">{{ t('pages.users.colStatus') }}</th>
            <th v-if="can('users:write')" class="users-page__th">
              {{ t('pages.users.colActions') }}
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="u in users.data.value" :key="u.id" class="users-page__row">
            <td class="users-page__td users-page__td--strong">
              {{ localizeUserName(u.full_name, u.username) }}
            </td>
            <td class="users-page__td">{{ u.username }}</td>
            <td class="users-page__td">{{ t(`roles.${u.role}`) }}</td>
            <td class="users-page__td">
              <UiStatus
                :tone="u.is_active ? 'ok' : 'neutral'"
                :label="u.is_active ? t('common.active') : t('common.inactive')"
              />
            </td>
            <td v-if="can('users:write')" class="users-page__td">
              <div class="users-page__actions">
                <UiButton
                  v-if="canEditUser(u)"
                  size="sm"
                  variant="ghost"
                  :disabled="updateMut.isPending.value"
                  @click="openEdit(u)"
                >
                  {{ t('pages.users.editButton') }}
                </UiButton>
                <UiButton
                  v-if="canToggleAdmin(u)"
                  size="sm"
                  variant="ghost"
                  :disabled="updateMut.isPending.value"
                  @click="toggleAdminRole(u)"
                >
                  {{
                    u.role === 'admin' ? t('pages.users.removeAdmin') : t('pages.users.makeAdmin')
                  }}
                </UiButton>
                <UiButton
                  v-if="canToggleActive(u) && u.is_active"
                  size="sm"
                  variant="ghost"
                  :disabled="updateMut.isPending.value"
                  @click="openHandover(u)"
                >
                  {{ t('pages.users.handoverButton') }}
                </UiButton>
                <UiButton
                  v-if="canToggleActive(u)"
                  size="sm"
                  :variant="u.is_active ? 'danger' : 'ghost'"
                  :disabled="updateMut.isPending.value"
                  @click="toggleActive(u)"
                >
                  {{ u.is_active ? t('pages.users.deactivate') : t('pages.users.activate') }}
                </UiButton>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
    </section>
  </main>
</template>

<style scoped>
.users-page {
  max-width: 1180px;
}

.users-page__panel {
  overflow-x: auto;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.users-page__toolbar {
  max-width: 340px;
  padding: var(--space-4);
  border-bottom: 1px solid var(--color-line-default);
}

.users-page__state {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.users-page__table {
  width: 100%;
  font-size: var(--font-size-md);
  border-collapse: collapse;
}

.users-page__th {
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

.users-page__td {
  padding: var(--space-3) var(--space-4);
  color: var(--color-ink-700);
  border-bottom: 1px solid var(--color-line-default);
}

.users-page__row:last-child .users-page__td {
  border-bottom: 0;
}

.users-page__td--strong {
  font-weight: 600;
  color: var(--color-ink-900);
}

.users-page__actions {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
}
</style>
