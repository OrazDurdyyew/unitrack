<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { type UserRole } from '@/entities/session';
import { useFacultiesQuery } from '@/entities/structure';
import { useUpdateUserMutation, type User } from '@/entities/user';
import { useAccess } from '@/shared/lib/access';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiSelect, UiStatus, UiTextField } from '@/shared/ui';

const props = defineProps<{
  user: User | null;
}>();

const open = defineModel<boolean>('open', { required: true });

const { t } = useI18n();
const { can } = useAccess();
const { localizeFaculty } = useLocalizer();
const faculties = useFacultiesQuery();
const updateMut = useUpdateUserMutation();

const fullName = ref('');
const role = ref<UserRole>('teacher');
const facultyId = ref('');

const needsFaculty = computed(
  () => role.value === 'dean' || role.value === 'vice_dean' || role.value === 'teacher',
);

const roleOptions = computed<{ value: UserRole; label: string }[]>(() => {
  const roles: UserRole[] = [
    'teacher',
    'vice_dean',
    'dean',
    'rectorate_staff',
    'prorector',
    'rector',
  ];
  if (can('admins:manage')) {
    roles.push('admin');
  }
  return roles.map((r) => ({ value: r, label: t(`roles.${r}`) }));
});

const facultyOptions = computed(() =>
  (faculties.data.value ?? []).map((f) => ({
    value: f.id,
    label: localizeFaculty(f.code || f.name),
  })),
);

watch(
  () => [open.value, props.user] as const,
  ([isOpen, u]) => {
    if (!isOpen || !u) return;
    fullName.value = u.full_name;
    role.value = u.role;
    facultyId.value = u.faculty_id ?? faculties.data.value?.[0]?.id ?? '';
    updateMut.reset();
  },
  { immediate: true },
);

function onSubmit(): void {
  if (!props.user || fullName.value.trim().length < 2) return;
  if (needsFaculty.value && !facultyId.value) return;
  updateMut.mutate(
    {
      id: props.user.id,
      body: {
        full_name: fullName.value.trim(),
        role: role.value,
        faculty_id: needsFaculty.value ? facultyId.value : null,
      },
    },
    {
      onSuccess: () => {
        open.value = false;
      },
    },
  );
}
</script>

<template>
  <UiDialog v-model:open="open" :title="t('pages.users.editTitle')">
    <form class="edit-user-form" @submit.prevent="onSubmit">
      <UiTextField v-model="fullName" :label="t('pages.users.colName')" />
      <UiSelect v-model="role" :label="t('pages.users.colRole')" :options="roleOptions" />
      <UiSelect
        v-if="needsFaculty"
        v-model="facultyId"
        :label="t('pages.groups.facultyLabel')"
        :options="facultyOptions"
      />
      <UiStatus v-if="updateMut.isError.value" tone="danger" :label="t('common.loadError')" />
    </form>
    <template #footer>
      <UiButton variant="ghost" @click="open = false">{{ t('common.cancel') }}</UiButton>
      <UiButton
        :loading="updateMut.isPending.value"
        :disabled="fullName.trim().length < 2 || (needsFaculty && !facultyId)"
        @click="onSubmit"
      >
        {{ t('common.save') }}
      </UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.edit-user-form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}
</style>
