import { createPinia, setActivePinia } from 'pinia';
import { beforeEach, describe, expect, it } from 'vitest';
import type { RouteLocationNormalized } from 'vue-router';

import { useSessionStore } from '@/entities/session';

import { authGuard, router } from './index';

function makeRoute(overrides: Partial<RouteLocationNormalized>): RouteLocationNormalized {
  return {
    name: 'home',
    path: '/',
    fullPath: '/',
    hash: '',
    query: {},
    params: {},
    matched: [],
    meta: {},
    redirectedFrom: undefined,
    ...overrides,
  };
}

describe('authGuard', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
  });

  it('перенаправляет неавторизованного пользователя на /login', async () => {
    const store = useSessionStore();
    store.initialized = true;

    const result = await authGuard(makeRoute({ path: '/reports', fullPath: '/reports' }));
    expect(result).toEqual({ name: 'login', query: { redirect: '/reports' } });
  });

  it('перенаправляет авторизованного пользователя со страницы /login на главную', async () => {
    const store = useSessionStore();
    store.initialized = true;
    store.accessToken = 'token';
    store.user = {
      id: '00000000-0000-0000-0000-000000000001',
      username: 'dean',
      full_name: 'Амангельдыев М. А.',
      role: 'dean',
      faculty_id: null,
      must_change_password: false,
      permissions: ['reports:read'],
    };

    const result = await authGuard(
      makeRoute({ name: 'login', path: '/login', fullPath: '/login', meta: { public: true } }),
    );
    expect(result).toEqual({ name: 'home' });
  });

  it('пропускает авторизованного пользователя на защищённый маршрут', async () => {
    const store = useSessionStore();
    store.initialized = true;
    store.accessToken = 'token';
    store.user = {
      id: '00000000-0000-0000-0000-000000000001',
      username: 'dean',
      full_name: 'Амангельдыев М. А.',
      role: 'dean',
      faculty_id: null,
      must_change_password: false,
      permissions: ['reports:read'],
    };

    const result = await authGuard(makeRoute({ path: '/', fullPath: '/' }));
    expect(result).toBe(true);
  });

  it('перенаправляет на главную при отсутствии нужного права маршрута', async () => {
    const store = useSessionStore();
    store.initialized = true;
    store.accessToken = 'token';
    store.user = {
      id: '00000000-0000-0000-0000-000000000001',
      username: 'teacher',
      full_name: 'Преподаватель',
      role: 'teacher',
      faculty_id: null,
      must_change_password: false,
      permissions: ['reports:read'],
    };

    const result = await authGuard(
      makeRoute({ path: '/users', fullPath: '/users', meta: { permission: 'users:read' } }),
    );
    expect(result).toEqual({ name: 'home' });
  });

  it('все ленивые маршруты возвращают компонент со свойством default', async () => {
    const loaders = router.getRoutes().flatMap((record) => {
      const comp = record.components?.default;
      return typeof comp === 'function'
        ? [{ path: record.path, loader: comp as () => Promise<{ default?: unknown }> }]
        : [];
    });
    const modules = await Promise.all(
      loaders.map(async ({ path, loader }) => ({ path, mod: await loader() })),
    );
    for (const { path, mod } of modules) {
      expect(mod.default, `route ${path} missing default export`).toBeTruthy();
    }
  }, 15_000);
});
