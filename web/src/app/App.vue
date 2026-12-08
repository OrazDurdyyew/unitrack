<script setup lang="ts">
import { computed, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { RouterView, useRoute } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import { resolveInstitutionLogoUrl, useInstitutionSettingsQuery } from '@/entities/settings';
import { ChangePasswordDialog } from '@/features/change-password';
import { readStoredLocale } from '@/shared/i18n';
import { provideAccess } from '@/shared/lib/access';
import { setActiveTimezone } from '@/shared/lib/date';
import { AppShell } from '@/widgets/app-shell';

const route = useRoute();
const session = useSessionStore();
const { locale } = useI18n();
const institution = useInstitutionSettingsQuery();

provideAccess(computed(() => session.permissions));

function syncInstitutionFavicon(logoUrl: string | null): void {
  const doc = globalThis.document;
  const existing = doc.querySelector<HTMLLinkElement>('link[rel="icon"]');
  if (logoUrl) {
    const link = existing ?? doc.createElement('link');
    link.rel = 'icon';
    link.href = logoUrl;
    link.setAttribute('data-institution-logo', 'true');
    if (!existing) {
      doc.head.append(link);
    }
  } else if (existing?.getAttribute('data-institution-logo') === 'true') {
    existing.remove();
  }
}

watch(
  () => institution.data.value,
  (inst) => {
    if (!inst) return;
    if (inst.timezone) {
      setActiveTimezone(inst.timezone);
    }
    const title = inst.institution_short_name || inst.institution_name;
    if (title) {
      globalThis.document.title = title;
    }
    syncInstitutionFavicon(resolveInstitutionLogoUrl(inst.logo_url));
    if (!readStoredLocale()) {
      locale.value = inst.default_locale;
    }
  },
  { immediate: true },
);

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
