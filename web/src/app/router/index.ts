import { createRouter, createWebHistory, type RouteLocationNormalized } from 'vue-router';

import { useSessionStore } from '@/entities/session';

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean;
  }
}

export async function authGuard(to: RouteLocationNormalized) {
  const session = useSessionStore();
  if (!session.initialized) {
    await session.bootstrap();
  }

  if (to.meta.public) {
    if (to.name === 'login' && session.isAuthenticated) {
      return { name: 'home' };
    }
    return true;
  }

  if (!session.isAuthenticated) {
    if (to.fullPath !== '/') {
      return { name: 'login', query: { redirect: to.fullPath } };
    }
    return { name: 'login' };
  }

  return true;
}

export const router = createRouter({
  history: createWebHistory(),
  routes: [
    {
      path: '/login',
      name: 'login',
      meta: { public: true },
      component: () => import('@/pages/login'),
    },
    {
      path: '/',
      name: 'home',
      component: () => import('@/pages/home'),
    },
    {
      path: '/groups',
      name: 'groups',
      component: () => import('@/pages/groups'),
    },
    {
      path: '/students',
      name: 'students',
      component: () => import('@/pages/students'),
    },
    {
      path: '/users',
      name: 'users',
      component: () => import('@/pages/users'),
    },
    {
      path: '/reports',
      name: 'reports',
      component: () => import('@/pages/reports'),
    },
    {
      path: '/reports/:id',
      name: 'report-detail',
      component: () => import('@/pages/report-detail'),
    },
    {
      path: '/change-requests',
      name: 'change-requests',
      component: () => import('@/pages/change-requests'),
    },
    {
      path: '/analytics',
      name: 'analytics',
      component: () => import('@/pages/analytics'),
    },
    {
      path: '/reasons',
      name: 'reasons',
      component: () => import('@/pages/reasons'),
    },
    {
      path: '/settings',
      name: 'settings',
      component: () => import('@/pages/settings'),
    },
  ],
});

router.beforeEach(authGuard);
