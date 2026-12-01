<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import type { UserRole } from '@/entities/session';
import { useFacultiesQuery } from '@/entities/structure';
import { useCreateUserMutation } from '@/entities/user';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty } = useLocalizer();
const faculties = useFacultiesQuery();
const createMut = useCreateUserMutation();

const username = ref('');
const fullName = ref('');
const role = ref<UserRole>('vice_dean');
const facultyId = ref('');
const password = ref('');

const needsFaculty = computed(
  () => role.value === 'dean' || role.value === 'vice_dean' || role.value === 'teacher',
);

const facultyOptions = computed(() =>
  (faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
);

const roleOptions = computed<{ value: UserRole; label: string }[]>(() => {
  const base: { value: UserRole; label: string }[] = [
    { value: 'rector', label: t('roles.rector') },
    { value: 'prorector', label: t('roles.prorector') },
    { value: 'rectorate_staff', label: t('roles.rectorate_staff') },
    { value: 'dean', label: t('roles.dean') },
    { value: 'vice_dean', label: t('roles.vice_dean') },
    { value: 'teacher', label: t('roles.teacher') },
  ];
  if (can('admins:manage')) {
    base.unshift({ value: 'admin', label: t('roles.admin') });
  }
  return base;
});

watch(
  () => [open.value, faculties.data.value] as const,
  ([isOpen, list]) => {
    if (isOpen && !facultyId.value && list?.[0]) {
      facultyId.value = list[0].id;
    }
  },
  { immediate: true },
);

const canSubmit = computed(() => {
  if (username.value.trim().length < 3 || fullName.value.trim().length < 2) return false;
  if (password.value.length < 10) return false;
  if (needsFaculty.value && !facultyId.value) return false;
  return true;
});

function onSubmit(): void {
  if (!canSubmit.value) return;
  createMut.mutate(
    {
      username: username.value.trim(),
      full_name: fullName.value.trim(),
      role: role.value,
      faculty_id: needsFaculty.value ? facultyId.value : null,
      password: password.value,
      must_change_password: true,
    },
    {
      onSuccess: () => {
        username.value = '';
        fullName.value = '';
        password.value = '';
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.users.createTitle')">
    <form class="create-user-form" @submit.prevent="onSubmit">
      <UiTextField v-model="username" :label="t('pages.users.colUsername')" />
      <UiTextField v-model="fullName" :label="t('pages.users.colName')" />
      <UiSelect v-model="role" :label="t('pages.users.colRole')" :options="roleOptions" />
      <UiSelect
        v-if="needsFaculty"
        v-model="facultyId"
        :label="t('pages.groups.facultyLabel')"
        :options="facultyOptions"
      />
      <UiTextField v-model="password" type="password" :label="t('pages.users.passwordLabel')" />
      <UiStatus v-if="createMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton :loading="createMut.isPending.value" :disabled="!canSubmit" @click="onSubmit">
        {{ t('common.create') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.create-user-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
