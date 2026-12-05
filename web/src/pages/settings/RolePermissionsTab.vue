<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';

import { useRolePermissionsQuery, useUpdateRolePermissionsMutation } from '@/entities/settings';
import { UiButton, UiSpinner, UiStatus } from '@/shared/ui';

interface PermissionGroupDef {
  id: 'reports' | 'changeRequests' | 'studentsGroups' | 'analyticsAudit' | 'systemUsers';
  perms: string[];
}

const PERMISSION_GROUPS: PermissionGroupDef[] = [
  {
    id: 'reports',
    perms: [
      'reports:read',
      'reports:create',
      'reports:submit',
      'reports:approve_dean',
      'reports:approve_rectorate',
    ],
  },
  {
    id: 'changeRequests',
    perms: [
      'change_requests:create',
      'change_requests:resolve_dean',
      'change_requests:resolve_rectorate',
    ],
  },
  {
    id: 'studentsGroups',
    perms: ['students:read', 'students:write', 'groups:read', 'groups:write', 'curators:assign'],
  },
  {
    id: 'analyticsAudit',
    perms: ['analytics:read', 'audit:read'],
  },
  {
    id: 'systemUsers',
    perms: [
      'users:read',
      'users:write',
      'structure:write',
      'reasons:write',
      'calendar:write',
      'admins:manage',
    ],
  },
];

const KNOWN_PERMS = new Set(PERMISSION_GROUPS.flatMap((g) => g.perms));

const i18n = useI18n();
const { t } = i18n;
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

const allPermissions = computed(() => query.data.value?.all_permissions ?? []);
const totalCount = computed(() => allPermissions.value.length);

const sections = computed(() => {
  const available = new Set(allPermissions.value);
  const out: { id: string; perms: string[] }[] = [];
  for (const g of PERMISSION_GROUPS) {
    const perms = g.perms.filter((p) => available.has(p));
    if (perms.length > 0) {
      out.push({ id: g.id, perms });
    }
  }
  const extra = allPermissions.value.filter((p) => !KNOWN_PERMS.has(p));
  if (extra.length > 0) {
    out.push({ id: 'other', perms: extra });
  }
  return out;
});

function roleCount(role: string, storedCount: number): number {
  return selectedRole.value === role ? draftPerms.value.length : storedCount;
}

function sectionEnabledCount(perms: string[]): number {
  return perms.filter((p) => draftPerms.value.includes(p)).length;
}

function permKey(perm: string): string {
  return perm.replace(':', '_');
}

function permTitle(perm: string): string {
  const key = `pages.settings.permissionsUi.items.${permKey(perm)}.title`;
  return i18n.te(key) ? t(key) : perm;
}

function permDesc(perm: string): string {
  const key = `pages.settings.permissionsUi.items.${permKey(perm)}.desc`;
  return i18n.te(key) ? t(key) : '';
}

function togglePerm(perm: string): void {
  saved.value = false;
  if (draftPerms.value.includes(perm)) {
    draftPerms.value = draftPerms.value.filter((p) => p !== perm);
  } else {
    draftPerms.value = [...draftPerms.value, perm];
  }
}

function toggleMany(perms: string[]): void {
  saved.value = false;
  const allSelected = perms.length > 0 && perms.every((p) => draftPerms.value.includes(p));
  if (allSelected) {
    const rm = new Set(perms);
    draftPerms.value = draftPerms.value.filter((p) => !rm.has(p));
  } else {
    const next = new Set(draftPerms.value);
    for (const p of perms) next.add(p);
    draftPerms.value = allPermissions.value.filter((p) => next.has(p));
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
    <header class="rp-tab__head">
      <h2 class="rp-tab__title">{{ t('pages.settings.permissionsUi.title') }}</h2>
      <p class="rp-tab__desc">{{ t('pages.settings.permissionsUi.desc') }}</p>
    </header>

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
          <span>{{ t(`roles.${item.role}`) }}</span>
          <span
            class="rp-tab__role-count"
            :class="{ 'rp-tab__role-count--active': selectedRole === item.role }"
          >
            {{ roleCount(item.role, item.permissions.length) }}/{{ totalCount }}
          </span>
        </button>
      </div>

      <div class="rp-tab__summary">
        <div class="rp-tab__summary-info">
          <strong class="rp-tab__summary-role">{{ t(`roles.${selectedRole}`) }}</strong>
          <span class="rp-tab__summary-count">
            {{
              t('pages.settings.permissionsUi.selectedCount', {
                enabled: draftPerms.length,
                total: totalCount,
              })
            }}
          </span>
        </div>
        <UiButton
          size="sm"
          variant="ghost"
          :disabled="totalCount === 0"
          @click="toggleMany(allPermissions)"
        >
          {{
            draftPerms.length === totalCount && totalCount > 0
              ? t('pages.settings.permissionsUi.clearAll')
              : t('pages.settings.permissionsUi.selectAll')
          }}
        </UiButton>
      </div>

      <div class="rp-tab__sections">
        <section v-for="sec in sections" :key="sec.id" class="rp-tab__section">
          <header class="rp-tab__section-head">
            <div class="rp-tab__section-meta">
              <h3 class="rp-tab__section-title">
                {{ t(`pages.settings.permissionsUi.groups.${sec.id}`) }}
              </h3>
              <span class="rp-tab__section-count">
                {{ sectionEnabledCount(sec.perms) }}/{{ sec.perms.length }}
              </span>
            </div>
            <UiButton size="sm" variant="ghost" @click="toggleMany(sec.perms)">
              {{
                sectionEnabledCount(sec.perms) === sec.perms.length
                  ? t('pages.settings.permissionsUi.clearAll')
                  : t('pages.settings.permissionsUi.selectAll')
              }}
            </UiButton>
          </header>

          <div class="rp-tab__grid">
            <label
              v-for="perm in sec.perms"
              :key="perm"
              class="rp-tab__perm-card"
              :class="{ 'rp-tab__perm-card--active': draftPerms.includes(perm) }"
            >
              <input
                type="checkbox"
                class="rp-tab__checkbox"
                :checked="draftPerms.includes(perm)"
                @change="togglePerm(perm)"
              />
              <span class="rp-tab__perm-body">
                <strong class="rp-tab__perm-title">{{ permTitle(perm) }}</strong>
                <span v-if="permDesc(perm)" class="rp-tab__perm-desc">{{ permDesc(perm) }}</span>
              </span>
            </label>
          </div>
        </section>
      </div>

      <div class="rp-tab__footer">
        <UiButton :loading="updateMut.isPending.value" @click="onSave">
          {{ t('common.save') }}
        </UiButton>
        <UiStatus v-if="saved" tone="ok" :label="t('pages.settings.saved')" />
        <UiStatus
          v-else-if="updateMut.isError.value"
          tone="danger"
          :label="t('common.loadError')"
        />
      </div>
    </template>
  </section>
</template>

<style scoped>
.rp-tab {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
  padding: var(--space-5);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-md);
  box-shadow: var(--shadow-sm);
}

.rp-tab__head {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.rp-tab__title {
  margin: 0;
  font-size: var(--font-size-lg);
  font-weight: 600;
  color: var(--color-ink-900);
}

.rp-tab__desc {
  margin: 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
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
}

.rp-tab__role-btn {
  display: inline-flex;
  gap: var(--space-2);
  align-items: center;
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
  font-weight: 600;
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-color: var(--color-green-600);
}

.rp-tab__role-count {
  padding: 0 var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  background: var(--color-surface-default);
  border-radius: var(--radius-full);
  font-variant-numeric: tabular-nums;
}

.rp-tab__role-count--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
}

.rp-tab__summary {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: center;
  justify-content: space-between;
  padding: var(--space-3) var(--space-4);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rp-tab__summary-info {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-3);
  align-items: baseline;
}

.rp-tab__summary-role {
  font-size: var(--font-size-md);
  color: var(--color-ink-900);
}

.rp-tab__summary-count {
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
  font-variant-numeric: tabular-nums;
}

.rp-tab__sections {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.rp-tab__section {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-4);
  background: var(--color-bg-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rp-tab__section-head {
  display: flex;
  flex-wrap: wrap;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
}

.rp-tab__section-meta {
  display: flex;
  gap: var(--space-2);
  align-items: center;
}

.rp-tab__section-title {
  margin: 0;
  font-size: var(--font-size-md);
  font-weight: 600;
  color: var(--color-ink-900);
}

.rp-tab__section-count {
  padding: 0 var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  background: var(--color-surface-default);
  border-radius: var(--radius-full);
  font-variant-numeric: tabular-nums;
}

.rp-tab__grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(100%, 260px), 1fr));
  gap: var(--space-2);
}

.rp-tab__perm-card {
  display: flex;
  gap: var(--space-3);
  align-items: flex-start;
  padding: var(--space-3);
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.rp-tab__perm-card--active {
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.rp-tab__checkbox {
  flex-shrink: 0;
  margin-top: var(--space-1);
  accent-color: var(--color-green-600);
}

.rp-tab__perm-body {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.rp-tab__perm-title {
  font-size: var(--font-size-sm);
  font-weight: 600;
  color: var(--color-ink-900);
}

.rp-tab__perm-desc {
  font-size: var(--font-size-xs);
  line-height: 1.4;
  color: var(--color-ink-500);
}

.rp-tab__footer {
  display: flex;
  gap: var(--space-3);
  align-items: center;
}
</style>
