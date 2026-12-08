<script setup lang="ts">
import { computed, reactive, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { useRoute, useRouter } from 'vue-router';
import { z } from 'zod';

import { AuthApiError, useSessionStore } from '@/entities/session';
import { resolveInstitutionLogoUrl, useInstitutionSettingsQuery } from '@/entities/settings';
import { UiButton, UiTextField } from '@/shared/ui';

const { t } = useI18n();
const router = useRouter();
const route = useRoute();
const session = useSessionStore();
const institution = useInstitutionSettingsQuery();

const brandTitle = computed(
  () => institution.data.value?.institution_short_name ?? t('pages.login.title'),
);
const brandSubtitle = computed(
  () => institution.data.value?.institution_name ?? t('pages.login.subtitle'),
);
const logoUrl = computed(() => resolveInstitutionLogoUrl(institution.data.value?.logo_url));

const username = ref('');
const password = ref('');
const submitting = ref(false);
const submitError = ref('');
const fieldErrors = reactive({ username: '', password: '' });

const loginSchema = z.object({
  username: z.string().trim().min(1, 'usernameRequired'),
  password: z.string().min(1, 'passwordRequired'),
});

function resolveRedirect(): string {
  const target = route.query.redirect;
  if (typeof target === 'string' && target.startsWith('/') && !target.startsWith('//')) {
    return target;
  }
  return '/';
}

function mapErrorCode(err: unknown): string {
  if (err instanceof AuthApiError) {
    if (err.code === 'invalid_credentials' || err.status === 401) {
      return t('pages.login.errors.invalidCredentials');
    }
    if (err.code === 'rate_limited' || err.status === 429) {
      return t('pages.login.errors.rateLimited');
    }
  }
  return t('pages.login.errors.unexpected');
}

async function onSubmit(): Promise<void> {
  submitError.value = '';
  fieldErrors.username = '';
  fieldErrors.password = '';

  const parsed = loginSchema.safeParse({
    username: username.value,
    password: password.value,
  });

  if (!parsed.success) {
    for (const issue of parsed.error.issues) {
      const key = issue.path[0];
      if (key === 'username') {
        fieldErrors.username = t('pages.login.errors.usernameRequired');
      }
      if (key === 'password') {
        fieldErrors.password = t('pages.login.errors.passwordRequired');
      }
    }
    return;
  }

  submitting.value = true;
  try {
    await session.login(parsed.data);
    await router.replace(resolveRedirect());
  } catch (err) {
    submitError.value = mapErrorCode(err);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <main class="login-page">
    <section class="login-page__card">
      <header class="login-page__brand">
        <img v-if="logoUrl" :src="logoUrl" :alt="brandTitle" class="login-page__logo" />
        <div v-else class="login-page__mark" aria-hidden="true">
          <svg
            class="login-page__mark-icon"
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
          <h1 class="login-page__title">{{ brandTitle }}</h1>
          <p class="login-page__subtitle">{{ brandSubtitle }}</p>
        </div>
      </header>

      <p v-if="submitError" class="login-page__alert" role="alert">
        {{ submitError }}
      </p>

      <form class="login-page__form" novalidate @submit.prevent="onSubmit">
        <UiTextField
          v-model="username"
          :label="t('pages.login.usernameLabel')"
          :placeholder="t('pages.login.usernamePlaceholder')"
          :error="fieldErrors.username"
          :disabled="submitting"
          autocomplete="username"
        />

        <UiTextField
          v-model="password"
          type="password"
          :label="t('pages.login.passwordLabel')"
          :placeholder="t('pages.login.passwordPlaceholder')"
          :error="fieldErrors.password"
          :disabled="submitting"
          autocomplete="current-password"
        />

        <UiButton class="login-page__submit" type="submit" :loading="submitting">
          {{ t('pages.login.submit') }}
        </UiButton>
      </form>
    </section>
  </main>
</template>

<style scoped>
.login-page {
  display: grid;
  place-items: center;
  min-height: 100vh;
  padding: var(--space-6);
  background: var(--color-bg-default);
}

.login-page__card {
  width: 100%;
  max-width: 400px;
  padding: var(--space-7);
  background: var(--color-surface-default);
  border-width: 1px;
  border-style: solid;
  border-color: var(--color-line-default);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-md);
}

.login-page__brand {
  display: flex;
  gap: var(--space-3);
  align-items: center;
  margin-bottom: var(--space-6);
}

.login-page__mark {
  display: grid;
  flex: none;
  place-items: center;
  width: 36px;
  height: 36px;
  color: var(--color-surface-default);
  background: var(--color-green-600);
  border-radius: var(--radius-md);
}

.login-page__mark-icon {
  width: 18px;
  height: 18px;
}

.login-page__logo {
  flex: none;
  width: 44px;
  height: 44px;
  object-fit: contain;
  border-radius: var(--radius-md);
}

.login-page__title {
  margin: 0;
  font-size: var(--font-size-xl);
  font-weight: 700;
  color: var(--color-ink-900);
  letter-spacing: -0.015em;
}

.login-page__subtitle {
  margin: var(--space-1) 0 0;
  font-size: var(--font-size-sm);
  color: var(--color-ink-500);
}

.login-page__alert {
  padding: var(--space-3);
  margin: 0 0 var(--space-4);
  font-size: var(--font-size-sm);
  font-weight: 500;
  color: var(--color-red-700);
  background: var(--color-red-50);
  border-radius: var(--radius-sm);
}

.login-page__form {
  display: flex;
  flex-direction: column;
  gap: var(--space-4);
}

.login-page__submit {
  width: 100%;
  margin-top: var(--space-2);
}
</style>
