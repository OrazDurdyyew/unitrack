import { computed, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';

const MAX_HISTORY_DEPTH = 50;

export function stripQueryAndHash(fullPath: string): string {
  const path = fullPath.split(/[?#]/)[0] ?? '';
  return path.length > 0 ? path : '/';
}

export function isPublicPath(fullPath: string): boolean {
  const path = stripQueryAndHash(fullPath);
  return path === '/login' || path.startsWith('/login/');
}

export function resolveFallbackParent(path: string): string | null {
  const normalized = stripQueryAndHash(path);
  if (normalized === '/') return null;
  if (normalized.startsWith('/groups/') && normalized.length > '/groups/'.length) {
    return '/groups';
  }
  if (normalized.startsWith('/students/') && normalized.length > '/students/'.length) {
    return '/students';
  }
  if (normalized.startsWith('/reports/') && normalized.length > '/reports/'.length) {
    return '/reports';
  }
  return '/';
}

export function resolvePathLabelKey(fullPath: string): string | null {
  const path = stripQueryAndHash(fullPath);
  if (path === '/') return 'nav.home';
  if (path === '/reports') return 'nav.reports';
  if (path.startsWith('/reports/')) return 'common.entityTypes.report';
  if (path === '/dormitory-check') return 'nav.dormitoryCheck';
  if (path === '/change-requests') return 'nav.changeRequests';
  if (path === '/analytics') return 'nav.analytics';
  if (path === '/students') return 'nav.students';
  if (path.startsWith('/students/')) return 'common.entityTypes.student';
  if (path === '/groups') return 'nav.groups';
  if (path.startsWith('/groups/')) return 'common.entityTypes.study_group';
  if (path === '/users') return 'nav.users';
  if (path === '/reasons') return 'nav.reasons';
  if (path === '/settings') return 'nav.settings';
  return null;
}

export function applyRouteToStack(stack: readonly string[], fullPath: string): string[] {
  if (isPublicPath(fullPath)) {
    return [...stack];
  }
  const path = stripQueryAndHash(fullPath);
  if (path === '/') {
    return ['/'];
  }
  if (stack.length === 0) {
    return [fullPath];
  }
  const next = [...stack];
  if (stripQueryAndHash(next[next.length - 1] ?? '') === path) {
    next[next.length - 1] = fullPath;
    return next;
  }
  if (next.length >= 2 && stripQueryAndHash(next[next.length - 2] ?? '') === path) {
    next.pop();
    next[next.length - 1] = fullPath;
    return next;
  }
  next.push(fullPath);
  if (next.length > MAX_HISTORY_DEPTH) {
    return next.slice(next.length - MAX_HISTORY_DEPTH);
  }
  return next;
}

/**
 * Управляет пошаговым возвратом назад по истории переходов внутри приложения
 * с резервным родительским маршрутом при прямом открытии страницы по ссылке.
 */
export function useBackNavigation() {
  const route = useRoute();
  const router = useRouter();
  const stack = ref<string[]>([]);
  let isSteppingBack = false;

  watch(
    () => route.fullPath,
    (fullPath) => {
      if (isSteppingBack) {
        isSteppingBack = false;
        if (stack.value.length > 0) {
          const updated = [...stack.value];
          updated[updated.length - 1] = fullPath;
          stack.value = updated;
        }
        return;
      }
      stack.value = applyRouteToStack(stack.value, fullPath);
    },
    { immediate: true },
  );

  const backTarget = computed<string | null>(() => {
    const currentPath = stripQueryAndHash(route.fullPath);
    if (currentPath === '/' || isPublicPath(currentPath)) {
      return null;
    }
    if (stack.value.length >= 2) {
      return stack.value[stack.value.length - 2] ?? null;
    }
    return resolveFallbackParent(currentPath);
  });

  const canGoBack = computed(() => backTarget.value !== null);
  const backTargetLabelKey = computed(() =>
    backTarget.value ? resolvePathLabelKey(backTarget.value) : null,
  );

  function goBack(): void {
    const target = backTarget.value;
    if (!target) return;
    if (stack.value.length >= 2) {
      stack.value = stack.value.slice(0, -1);
    }
    isSteppingBack = true;
    const rawState: unknown = globalThis.window.history.state;
    const historyBack =
      typeof rawState === 'object' && rawState !== null && 'back' in rawState
        ? (rawState as { back?: unknown }).back
        : undefined;
    if (typeof historyBack === 'string' && historyBack === target) {
      router.back();
      return;
    }
    void router.push(target);
  }

  return {
    backTarget,
    canGoBack,
    backTargetLabelKey,
    goBack,
  };
}
