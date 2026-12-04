import { defineStore } from 'pinia';
import { computed, ref } from 'vue';

import {
  getMeRequest,
  loginRequest,
  logoutRequest,
  refreshTokenRequest,
  type LoginRequest,
  type LoginResponse,
  type MeResponse,
} from '../api/auth';

// Обновляем access-токен за 60 секунд до истечения (проектный документ §8, план E2).
const REFRESH_MARGIN_MS = 60_000;
const MIN_REFRESH_DELAY_MS = 5_000;

export const useSessionStore = defineStore('session', () => {
  // Access-токен хранится только в памяти; refresh — в httpOnly cookie.
  const accessToken = ref<string | null>(null);
  const expiresAt = ref<number | null>(null);
  const user = ref<MeResponse | null>(null);
  const initialized = ref(false);

  let refreshTimer: ReturnType<typeof setTimeout> | null = null;
  let refreshInFlight: Promise<boolean> | null = null;
  let bootstrapInFlight: Promise<void> | null = null;

  const isAuthenticated = computed(() => Boolean(accessToken.value && user.value));
  const permissions = computed<readonly string[]>(() => user.value?.permissions ?? []);

  function clearRefreshTimer(): void {
    if (refreshTimer !== null) {
      clearTimeout(refreshTimer);
      refreshTimer = null;
    }
  }

  function clearSession(): void {
    clearRefreshTimer();
    accessToken.value = null;
    expiresAt.value = null;
    user.value = null;
  }

  function applyTokens(tokens: LoginResponse): void {
    accessToken.value = tokens.access_token;
    const ttlMs = tokens.expires_in * 1000;
    expiresAt.value = Date.now() + ttlMs;

    clearRefreshTimer();
    const delay = Math.max(ttlMs - REFRESH_MARGIN_MS, MIN_REFRESH_DELAY_MS);
    refreshTimer = setTimeout(() => {
      void refresh();
    }, delay);
  }

  async function login(credentials: LoginRequest): Promise<void> {
    const tokens = await loginRequest(credentials);
    applyTokens(tokens);
    try {
      user.value = await getMeRequest();
      initialized.value = true;
    } catch (err) {
      clearSession();
      throw err;
    }
  }

  async function refresh(): Promise<boolean> {
    if (refreshInFlight) return refreshInFlight;

    refreshInFlight = (async () => {
      try {
        const tokens = await refreshTokenRequest();
        applyTokens(tokens);
        return true;
      } catch {
        clearSession();
        return false;
      } finally {
        refreshInFlight = null;
      }
    })();

    return refreshInFlight;
  }

  async function bootstrap(): Promise<void> {
    if (initialized.value) return;
    if (bootstrapInFlight) return bootstrapInFlight;

    bootstrapInFlight = (async () => {
      try {
        const ok = await refresh();
        if (ok) {
          user.value = await getMeRequest();
        }
      } catch {
        clearSession();
      } finally {
        initialized.value = true;
        bootstrapInFlight = null;
      }
    })();

    return bootstrapInFlight;
  }

  async function refreshMe(): Promise<void> {
    if (!accessToken.value) return;
    user.value = await getMeRequest();
  }

  async function logout(): Promise<void> {
    try {
      if (accessToken.value) {
        await logoutRequest();
      }
    } catch {
      // Даже если сервер недоступен или токен уже отозван, локальную сессию очищаем.
    } finally {
      clearSession();
      initialized.value = true;
    }
  }

  return {
    accessToken,
    expiresAt,
    user,
    initialized,
    isAuthenticated,
    permissions,
    login,
    refresh,
    refreshMe,
    bootstrap,
    logout,
  };
});
