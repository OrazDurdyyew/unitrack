<script setup lang="ts">
import { computed } from 'vue';
import { RouterView, useRoute } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { ChangePasswordDialog } from '@/features/change-password';
import { provideAccess } from '@/shared/lib/access';
import { AppShell } from '@/widgets/app-shell';

const route = useRoute();
const session = useSessionStore();

provideAccess(computed(() => session.permissions));

const isPublicRoute = computed(() => Boolean(route.meta.public));
const mustChangePassword = computed(
  () => session.isAuthenticated && Boolean(session.user?.must_change_password),
);
</script>

<template>
  <RouterView v-if="isPublicRoute" />
  <AppShell v-else>
    <RouterView />
    <ChangePasswordDialog v-if="mustChangePassword" />
  </AppShell>
</template>
