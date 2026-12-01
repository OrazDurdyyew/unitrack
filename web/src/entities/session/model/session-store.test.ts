import { createPinia, setActivePinia } from 'pinia';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import * as authApi from '../api/auth';
import { useSessionStore } from './session-store';

vi.mock('../api/auth', () => ({
  loginRequest: vi.fn(),
  refreshTokenRequest: vi.fn(),
  logoutRequest: vi.fn(),
  getMeRequest: vi.fn(),
}));

const mockUser: authApi.MeResponse = {
  id: '00000000-0000-0000-0000-000000000001',
  username: 'dean',
  full_name: 'Амангельдыев М. А.',
  role: 'dean',
  faculty_id: '00000000-0000-0000-0000-000000000010',
  must_change_password: false,
  permissions: ['reports:read', 'reports:approve_dean'],
};

describe('useSessionStore', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    vi.useFakeTimers();
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.useRealTimers();
  });

  it('сохраняет access-токен в памяти и загружает профиль при входе', async () => {
    vi.mocked(authApi.loginRequest).mockResolvedValue({
      access_token: 'token-1',
      token_type: 'Bearer',
      expires_in: 900,
    });
    vi.mocked(authApi.getMeRequest).mockResolvedValue(mockUser);

    const store = useSessionStore();
    await store.login({ username: 'dean', password: 'secret-password' });

    expect(store.accessToken).toBe('token-1');
    expect(store.user?.username).toBe('dean');
    expect(store.isAuthenticated).toBe(true);
    expect(store.permissions).toEqual(['reports:read', 'reports:approve_dean']);
  });

  it('автоматически обновляет токен за 1 минуту до истечения', async () => {
    vi.mocked(authApi.loginRequest).mockResolvedValue({
      access_token: 'token-1',
      token_type: 'Bearer',
      expires_in: 900,
    });
    vi.mocked(authApi.getMeRequest).mockResolvedValue(mockUser);
    vi.mocked(authApi.refreshTokenRequest).mockResolvedValue({
      access_token: 'token-2',
      token_type: 'Bearer',
      expires_in: 900,
    });

    const store = useSessionStore();
    await store.login({ username: 'dean', password: 'secret-password' });

    await vi.advanceTimersByTimeAsync(840_000);
    expect(authApi.refreshTokenRequest).toHaveBeenCalledTimes(1);
    expect(store.accessToken).toBe('token-2');
  });

  it('очищает сессию при выходе', async () => {
    vi.mocked(authApi.loginRequest).mockResolvedValue({
      access_token: 'token-1',
      token_type: 'Bearer',
      expires_in: 900,
    });
    vi.mocked(authApi.getMeRequest).mockResolvedValue(mockUser);
    vi.mocked(authApi.logoutRequest).mockResolvedValue();

    const store = useSessionStore();
    await store.login({ username: 'dean', password: 'secret-password' });
    await store.logout();

    expect(store.accessToken).toBeNull();
    expect(store.user).toBeNull();
    expect(store.isAuthenticated).toBe(false);
  });

  it('помечает сессию инициализированной даже если refresh не удался при bootstrap', async () => {
    vi.mocked(authApi.refreshTokenRequest).mockRejectedValue(new Error('401'));

    const store = useSessionStore();
    await store.bootstrap();

    expect(store.initialized).toBe(true);
    expect(store.isAuthenticated).toBe(false);
  });
});
