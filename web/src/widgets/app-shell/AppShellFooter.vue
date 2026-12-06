<script setup lang="ts">
import { computed } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { supportedLocales, writeStoredLocale, type Locale } from '@/shared/i18n';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton } from '@/shared/ui';

import NotificationsButton from './NotificationsButton.vue';

const { t, locale } = useI18n();
const { localizeUserName } = useLocalizer();
const router = useRouter();
const session = useSessionStore();

const displayName = computed(() => {
  return localizeUserName(session.user?.full_name, session.user?.username);
});

const initials = computed(() => {
  const name = displayName.value.trim();
  if (!name) return 'UT';
  return name
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() ?? '')
    .join('');
});

const roleLabel = computed(() => {
  const role = session.user?.role;
  return role ? t(`roles.${role}`) : '';
});

function setLocale(next: Locale): void {
  locale.value = next;
  writeStoredLocale(next);
}

async function onLogout(): Promise<void> {
  await session.logout();
  await router.replace({ name: 'login' });
}
</script>

<template>
  <div class="app-shell-footer">
    <div class="app-shell-footer__locales">
      <button
        v-for="loc in supportedLocales"
        :key="loc"
        type="button"
        class="app-shell-footer__locale-btn"
        :class="{ 'app-shell-footer__locale-btn--active': locale === loc }"
        @click="setLocale(loc)"
      >
        {{ loc === 'ru' ? t('nav.localeRu') : t('nav.localeTk') }}
      </button>
    </div>

    <NotificationsButton v-if="session.user" />

    <div v-if="session.user" class="app-shell-footer__user">
      <div class="app-shell-footer__avatar">{{ initials }}</div>
      <div class="app-shell-footer__user-info">
        <strong class="app-shell-footer__user-name">{{ displayName }}</strong>
        <span class="app-shell-footer__user-role">{{ roleLabel }}</span>
      </div>
    </div>

    <UiButton variant="ghost" size="sm" @click="onLogout">
      {{ t('nav.logout') }}
    </UiButton>
  </div>
</template>

<style scoped>
.app-shell-footer {
  display: flex;
  flex-direction: column;
  gap: var(--space-3);
  padding: var(--space-3) var(--space-2) 0;
  margin-top: auto;
  border-top: 1px solid var(--color-line-default);
}

.app-shell-footer__locales {
  display: flex;
  gap: var(--space-1);
}

.app-shell-footer__locale-btn {
  padding: var(--space-1) var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 600;
  color: var(--color-ink-500);
  cursor: pointer;
  background: transparent;
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-xs);
}

.app-shell-footer__locale-btn--active {
  color: var(--color-green-700);
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.app-shell-footer__user {
  display: flex;
  gap: var(--space-2);
  align-items: center;
}

.app-shell-footer__avatar {
  display: grid;
  flex: none;
  place-items: center;
  width: 30px;
  height: 30px;
  font-size: var(--font-size-xs);
  font-weight: 700;
  color: var(--color-green-700);
  background: var(--color-green-100);
  border-radius: var(--radius-full);
}

.app-shell-footer__user-info {
  min-width: 0;
}

.app-shell-footer__user-name {
  display: block;
  overflow: hidden;
  text-overflow: ellipsis;
  font-size: var(--font-size-sm);
  color: var(--color-ink-900);
  white-space: nowrap;
}

.app-shell-footer__user-role {
  display: block;
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
}
</style>
