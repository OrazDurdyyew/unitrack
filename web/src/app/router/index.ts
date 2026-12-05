import { createRouter, createWebHistory, type RouteLocationNormalized } from 'vue-router';

import { useSessionStore } from '@/entities/session';
import type { Permission } from '@/shared/lib/access';

declare module 'vue-router' {
  interface RouteMeta {
    public?: boolean;
    permission?: Permission;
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

  if (to.meta.permission && !session.permissions.includes(to.meta.permission)) {
    return { name: 'home' };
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
      meta: { permission: 'groups:read' },
      component: () => import('@/pages/groups'),
    },
    {
      path: '/groups/:id',
      name: 'group-detail',
      meta: { permission: 'groups:read' },
      component: () => import('@/pages/group-detail'),
    },
    {
      path: '/students',
      name: 'students',
      meta: { permission: 'students:read' },
      component: () => import('@/pages/students'),
    },
    {
      path: '/students/:id',
      name: 'student-detail',
      meta: { permission: 'students:read' },
      component: () => import('@/pages/student-detail'),
    },
    {
      path: '/users',
      name: 'users',
      meta: { permission: 'users:read' },
      component: () => import('@/pages/users'),
    },
    {
      path: '/reports',
      name: 'reports',
      meta: { permission: 'reports:read' },
      component: () => import('@/pages/reports'),
    },
    {
      path: '/reports/:id',
      name: 'report-detail',
      meta: { permission: 'reports:read' },
      component: () => import('@/pages/report-detail'),
    },
    {
      path: '/dormitory-check',
      name: 'dormitory-check',
      meta: { permission: 'reports:read' },
      component: () => import('@/pages/dormitory-check'),
    },
    {
      path: '/change-requests',
      name: 'change-requests',
      meta: { permission: 'reports:read' },
      component: () => import('@/pages/change-requests'),
    },
    {
      path: '/analytics',
      name: 'analytics',
      meta: { permission: 'analytics:read' },
      component: () => import('@/pages/analytics'),
    },
    {
      path: '/reasons',
      name: 'reasons',
      meta: { permission: 'reasons:write' },
      component: () => import('@/pages/reasons'),
    },
    {
      path: '/settings',
      name: 'settings',
      meta: { permission: 'structure:write' },
      component: () => import('@/pages/settings'),
    },
  ],
});

router.beforeEach(authGuard);
