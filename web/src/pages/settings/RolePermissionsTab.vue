<script setup lang="ts">
import { ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useRolePermissionsQuery, useUpdateRolePermissionsMutation } from '@/entities/settings';
import { UiButton, UiSpinner, UiStatus } from '@/shared/ui';

const { t } = useI18n();
const query = useRolePermissionsQuery();
const updateMut = useUpdateRolePermissionsMutation();

const selectedRole = ref('dean');
const draftPerms = ref<string[]>([]);
const saved = ref(false);

watch(
  () => [query.data.value, selectedRole.value] as const,
  ([data, role]) => {
    const item = data?.items.find((i) => i.role === role);
    draftPerms.value = item ? [...item.permissions] : [];
    saved.value = false;
  },
  { immediate: true },
);

function togglePerm(perm: string): void {
  saved.value = false;
  if (draftPerms.value.includes(perm)) {
    draftPerms.value = draftPerms.value.filter((p) => p !== perm);
  } else {
    draftPerms.value = [...draftPerms.value, perm];
  }
}

function onSave(): void {
  updateMut.mutate(
    { role: selectedRole.value, permissions: draftPerms.value },
    {
      onSuccess: () => {
        saved.value = true;
      },
    },
  );
}
</script>

<template>
  <section class="rp-tab">
    <div v-if="query.isPending.value" class="rp-tab__center"><UiSpinner /></div>
    <div v-else-if="query.isError.value" class="rp-tab__center">
      <UiStatus tone="danger" :label="t('common.loadError')" />
    </div>
    <template v-else-if="query.data.value">
      <div class="rp-tab__roles">
        <button
          v-for="item in query.data.value.items"
          :key="item.role"
          type="button"
          class="rp-tab__role-btn"
          :class="{ 'rp-tab__role-btn--active': selectedRole === item.role }"
          @click="selectedRole = item.role"
        >
          {{ t(`roles.${item.role}`) }}
        </button>
      </div>

      <div class="rp-tab__grid">
        <label
          v-for="perm in query.data.value.all_permissions"
          :key="perm"
          class="rp-tab__perm-item"
        >
          <input type="checkbox" :checked="draftPerms.includes(perm)" @change="togglePerm(perm)" />
          <span>{{ perm }}</span>
        </label>
      </div>

      <div class="rp-tab__footer">
        <UiButton :loading="updateMut.isPending.value" @click="onSave">
          {{ t('common.save') }}
        </UiButton>
        <UiStatus v-if="saved" tone="ok" :label="t('pages.settings.saved')" />
      </div>
    </template>
  </section>
</template>

<style scoped>
.rp-tab {
  padding: var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.rp-tab__center {
  display: flex;
  justify-content: center;
  padding: var(--space-7);
}

.rp-tab__roles {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  margin-bottom: var(--space-4);
}

.rp-tab__role-btn {
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-sm);
  font-weight: 500;
  color: var(--color-ink-700);
  cursor: pointer;
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rp-tab__role-btn--active {
  color: var(--color-surface-default);
  background: var(--color-accent-primary);
  border-color: var(--color-accent-primary);
}

.rp-tab__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(240px, 1fr));
  gap: var(--space-3);
  margin-bottom: var(--space-5);
}

.rp-tab__perm-item {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
  cursor: pointer;
}

.rp-tab__footer {
  display: flex;
  gap: var(--space-3);
  align-items: center;
}
</style>
