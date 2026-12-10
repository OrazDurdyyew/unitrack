<script setup lang="ts">
import { computed, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRouter } from 'vue-router';

import {
  useMarkAllNotificationsReadMutation,
  useMarkNotificationReadMutation,
  useNotificationsQuery,
  type Notification,
} from '@/entities/notification';
import { formatAshgabatDateTime } from '@/shared/lib/date';
import { useLocalizer } from '@/shared/lib/localizer';
import { UiButton, UiDialog, UiEmptyState, UiSpinner } from '@/shared/ui';

const { t } = useI18n();
const { localizeNotificationBody, localizeNotificationTitle } = useLocalizer();
const router = useRouter();
const open = ref(false);
const notifications = useNotificationsQuery();
const markOne = useMarkNotificationReadMutation();
const markAll = useMarkAllNotificationsReadMutation();

const unreadCount = computed(() => notifications.data.value?.unread_count ?? 0);
const items = computed(() => notifications.data.value?.items ?? []);

function onSelectNotification(n: Notification): void {
  if (!n.is_read) {
    markOne.mutate(n.id);
  }
  if (n.entity_type === 'report' && n.entity_id) {
    open.value = false;
    void router.push(`/reports/${n.entity_id}`);
    return;
  }
  if (n.entity_type === 'change_request') {
    open.value = false;
    void router.push('/change-requests');
  }
}
</script>

<template>
  <button type="button" class="notif-btn" @click="open = true">
    <span>{{ t('pages.notifications.button') }}</span>
    <span v-if="unreadCount > 0" class="notif-btn__badge">{{ unreadCount }}</span>
  </button>

  <UiDialog v-model:open="open" :title="t('pages.notifications.title')">
    <div v-if="notifications.isPending.value" class="notif-list__state">
      <UiSpinner />
    </div>
    <UiEmptyState v-else-if="items.length === 0" :title="t('pages.notifications.empty')" />
    <div v-else class="notif-list">
      <button
        v-for="n in items"
        :key="n.id"
        type="button"
        class="notif-list__item"
        :class="{ 'notif-list__item--unread': !n.is_read }"
        @click="onSelectNotification(n)"
      >
        <strong class="notif-list__title">{{
          localizeNotificationTitle(n.event_type, n.title)
        }}</strong>
        <span class="notif-list__body">{{ localizeNotificationBody(n.body) }}</span>
        <span class="notif-list__time">{{ formatAshgabatDateTime(n.created_at) }}</span>
      </button>
    </div>
    <template #footer>
      <UiButton
        v-if="unreadCount > 0"
        variant="ghost"
        size="sm"
        :loading="markAll.isPending.value"
        @click="markAll.mutate()"
      >
        {{ t('pages.notifications.markAllRead') }}
      </UiButton>
      <UiButton variant="ghost" size="sm" @click="open = false">{{ t('ui.close') }}</UiButton>
    </template>
  </UiDialog>
</template>

<style scoped>
.notif-btn {
  display: flex;
  gap: var(--space-2);
  align-items: center;
  justify-content: space-between;
  width: 100%;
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

.notif-btn__badge {
  padding: 0 var(--space-2);
  font-size: var(--font-size-xs);
  font-weight: 700;
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-radius: var(--radius-full);
}

.notif-list__state {
  display: flex;
  justify-content: center;
  padding: var(--space-5);
}

.notif-list {
  display: flex;
  flex-direction: column;
  gap: var(--space-2);
  max-height: 360px;
  overflow-y: auto;
}

.notif-list__item {
  display: flex;
  flex-direction: column;
  gap: var(--space-1);
  padding: var(--space-3);
  text-align: left;
  cursor: pointer;
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-sm);
}

.notif-list__item--unread {
  background: var(--color-green-50);
  border-color: var(--color-green-600);
}

.notif-list__title {
  font-size: var(--font-size-sm);
  color: var(--color-ink-900);
}

.notif-list__body {
  font-size: var(--font-size-sm);
  color: var(--color-ink-700);
}

.notif-list__time {
  font-size: var(--font-size-xs);
  color: var(--color-ink-400);
  font-variant-numeric: tabular-nums;
}
</style>
