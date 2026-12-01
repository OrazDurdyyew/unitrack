<script setup lang="ts">
import { computed } from 'vue';
import { RouterView, useRoute } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { provideAccess } from '@/shared/lib/access';
import { AppShell } from '@/widgets/app-shell';

const route = useRoute();
const session = useSessionStore();

provideAccess(computed(() => session.permissions));

const isPublicRoute = computed(() => Boolean(route.meta.public));
</script>

<template>
  <RouterView v-if="isPublicRoute" />
  <AppShell v-else>
    <RouterView />
  </AppShell>
</template>
