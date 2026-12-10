<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterLink, useRoute } from 'vue-router';

import { resolveInstitutionLogoUrl, useInstitutionSettingsQuery } from '@/entities/settings';
import { useAccess } from '@/shared/lib/access';

import AppShellBackButton from './AppShellBackButton.vue';
import AppShellFooter from './AppShellFooter.vue';
import { useBackNavigation } from './back-navigation';

const { t } = useI18n();
const { can } = useAccess();
const route = useRoute();
const institution = useInstitutionSettingsQuery();
const menuOpen = ref(false);
const { canGoBack, backTargetLabelKey, goBack } = useBackNavigation();

const backTargetLabel = computed(() =>
  backTargetLabelKey.value ? t(backTargetLabelKey.value) : '',
);

const brandName = computed(() => institution.data.value?.institution_short_name ?? t('app.name'));
const brandInstitute = computed(
  () => institution.data.value?.institution_name ?? t('app.institute'),
);
const logoUrl = computed(() => resolveInstitutionLogoUrl(institution.data.value?.logo_url));

watch(
  () => route.fullPath,
  () => {
    menuOpen.value = false;
  },
);
</script>

<template>
  <div class="app-shell">
    <header class="app-shell__topbar">
      <button
        type="button"
        class="app-shell__menu-btn"
        :aria-expanded="menuOpen"
        @click="menuOpen = !menuOpen"
      >
        <svg viewBox="0 0 24 24" aria-hidden="true" class="app-shell__menu-icon">
          <path d="M4 6h16M4 12h16M4 18h16" />
        </svg>
      </button>
      <img v-if="logoUrl" :src="logoUrl" :alt="brandName" class="app-shell__topbar-logo" />
      <strong class="app-shell__brand-name app-shell__topbar-brand">{{ brandName }}</strong>
      <AppShellBackButton
        v-if="canGoBack"
        compact
        :target-label="backTargetLabel"
        class="app-shell__topbar-back"
        @click="goBack"
      />
    </header>

    <div v-if="menuOpen" class="app-shell__backdrop" aria-hidden="true" @click="menuOpen = false" />

    <aside class="app-shell__sidebar" :class="{ 'app-shell__sidebar--open': menuOpen }">
      <div class="app-shell__brand">
        <img v-if="logoUrl" :src="logoUrl" :alt="brandName" class="app-shell__logo" />
        <div v-else class="app-shell__mark" aria-hidden="true">
          <svg
            class="app-shell__mark-icon"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            stroke-width="2.4"
            stroke-linecap="round"
            stroke-linejoin="round"
          >
            <path d="M5 12.5l4.5 4.5L19 7.5" />
          </svg>
        </div>
        <div>
          <strong class="app-shell__brand-name">{{ brandName }}</strong>
          <span class="app-shell__brand-sub">{{ brandInstitute }}</span>
        </div>
      </div>

      <nav class="app-shell__nav">
        <span class="app-shell__nav-group">{{ t('nav.main') }}</span>
        <RouterLink class="app-shell__link" active-class="app-shell__link--active" to="/">
          {{ t('nav.home') }}
        </RouterLink>
        <RouterLink
          v-if="can('reports:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/reports"
        >
          {{ t('nav.reports') }}
        </RouterLink>
        <RouterLink
          v-if="can('reports:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/dormitory-check"
        >
          {{ t('nav.dormitoryCheck') }}
        </RouterLink>
        <RouterLink
          v-if="can('reports:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/change-requests"
        >
          {{ t('nav.changeRequests') }}
        </RouterLink>
        <RouterLink
          v-if="can('analytics:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/analytics"
        >
          {{ t('nav.analytics') }}
        </RouterLink>

        <span
          v-if="can('students:read') || can('groups:read') || can('users:read')"
          class="app-shell__nav-group"
        >
          {{ t('nav.directory') }}
        </span>
        <RouterLink
          v-if="can('students:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/students"
        >
          {{ t('nav.students') }}
        </RouterLink>
        <RouterLink
          v-if="can('groups:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/groups"
        >
          {{ t('nav.groups') }}
        </RouterLink>
        <RouterLink
          v-if="can('users:read')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/users"
        >
          {{ t('nav.users') }}
        </RouterLink>
        <RouterLink
          v-if="can('reasons:write')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/reasons"
        >
          {{ t('nav.reasons') }}
        </RouterLink>
        <RouterLink
          v-if="can('structure:write') || can('calendar:write')"
          class="app-shell__link"
          active-class="app-shell__link--active"
          to="/settings"
        >
          {{ t('nav.settings') }}
        </RouterLink>
      </nav>

      <AppShellFooter />
    </aside>

    <div class="app-shell__content">
      <div v-if="canGoBack" class="app-shell__backbar">
        <AppShellBackButton :target-label="backTargetLabel" @click="goBack" />
      </div>
      <slot />
    </div>
  </div>
</template>

<style scoped>
.app-shell {
  display: grid;
  grid-template-columns: 240px 1fr;
  max-width: 100%;
  min-height: 100dvh;
  overflow-x: clip;
  background: var(--color-bg-default);
}

.app-shell__sidebar {
  display: flex;
  flex-direction: column;
  padding: var(--space-5) var(--space-3);
  background: var(--color-surface-default);
  border-right: 1px solid var(--color-line-default);
}

.app-shell__brand {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  padding: var(--space-1) var(--space-2) var(--space-5);
}

.app-shell__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 28px;
  height: 28px;
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-radius: var(--radius-sm);
}

.app-shell__mark-icon {
  width: 16px;
  height: 16px;
}

.app-shell__logo {
  flex: none;
  width: 36px;
  height: 36px;
  object-fit: contain;
  border-radius: var(--radius-sm);
}

.app-shell__topbar-logo {
  flex: none;
  width: 24px;
  height: 24px;
  object-fit: contain;
  border-radius: var(--radius-sm);
}

.app-shell__brand-name {
  display: block;
  font-size: var(--font-size-lg);
  color: var(--color-ink-900);
}

.app-shell__brand-sub {
  display: block;
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
}

.app-shell__nav {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
}

.app-shell__nav-group {
  padding: var(--space-3) var(--space-2) var(--space-1);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-400);
  text-transform: uppercase;
  letter-spacing: 0.08em;
}

.app-shell__link {
  display: flex;
  align-items: center;
  padding: var(--space-2) var(--space-3);
  font-size: var(--font-size-md);
  font-weight: 500;
  color: var(--color-ink-700);
  text-decoration: none;
  border-radius: var(--radius-sm);
}

.app-shell__link--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
}

.app-shell__link--disabled {
  color: var(--color-ink-400);
  cursor: default;
}

.app-shell__topbar {
  display: none;
}

.app-shell__backdrop {
  display: none;
}

.app-shell__menu-btn {
  display: grid;
  place-items: center;
  width: 36px;
  height: 36px;
  padding: 0;
  color: var(--color-ink-900);
  cursor: pointer;
  background: transparent;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.app-shell__menu-icon {
  width: 18px;
  height: 18px;
  fill: none;
  stroke: currentcolor;
  stroke-width: 2;
  stroke-linecap: round;
}

.app-shell__content {
  width: 100%;
  min-width: 0;
  max-width: 100%;
  padding: var(--space-6);
}

.app-shell__backbar {
  display: flex;
  align-items: center;
  margin-bottom: var(--space-4);
}

.app-shell__topbar-brand {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.app-shell__topbar-back {
  margin-left: auto;
}

@media (width <= 860px) {
  .app-shell {
    display: flex;
    flex-direction: column;
  }

  .app-shell__topbar {
    position: sticky;
    top: 0;
    z-index: 20;
    display: flex;
    gap: var(--space-3);
    align-items: center;
    padding: var(--space-3) var(--space-4);
    background: var(--color-surface-default);
    border-bottom: 1px solid var(--color-line-default);
  }

  .app-shell__backdrop {
    position: fixed;
    inset: 0;
    z-index: 29;
    display: block;
    background: var(--color-overlay-default);
  }

  .app-shell__sidebar {
    position: fixed;
    inset: 0 auto 0 0;
    z-index: 30;
    width: 260px;
    max-width: 82vw;
    overflow-y: auto;
    box-shadow: var(--shadow-md);
    transform: translateX(-100%);
    transition: transform 0.18s ease;
  }

  .app-shell__sidebar--open {
    transform: translateX(0);
  }

  .app-shell__content {
    padding: var(--space-4);
  }

  .app-shell__backbar {
    display: none;
  }
}

@media (width <= 640px) {
  .app-shell__topbar {
    padding: var(--space-2) var(--space-3);
  }

  .app-shell__content {
    padding: var(--space-3);
  }
}
</style>
