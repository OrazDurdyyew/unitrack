import { computed, inject, provide, type ComputedRef, type InjectionKey } from 'vue';

import type { Permission } from './types';

export interface AccessContext {
  permissions: ComputedRef<readonly string[]>;
  can: (action: Permission) => boolean;
  canAny: (actions: readonly Permission[]) => boolean;
}

const ACCESS_KEY: InjectionKey<AccessContext> = Symbol('unitrack-access');

export function hasPermission(
  permissions: readonly string[] | undefined,
  action: Permission,
): boolean {
  if (!permissions) return false;
  return permissions.includes(action);
}

export function hasAnyPermission(
  permissions: readonly string[] | undefined,
  actions: readonly Permission[],
): boolean {
  if (!permissions || actions.length === 0) return false;
  return actions.some((action) => permissions.includes(action));
}

export function createAccessContext(
  permissionsSource: ComputedRef<readonly string[]>,
): AccessContext {
  return {
    permissions: permissionsSource,
    can: (action: Permission) => hasPermission(permissionsSource.value, action),
    canAny: (actions: readonly Permission[]) => hasAnyPermission(permissionsSource.value, actions),
  };
}

export function provideAccess(permissionsSource: ComputedRef<readonly string[]>): AccessContext {
  const ctx = createAccessContext(permissionsSource);
  provide(ACCESS_KEY, ctx);
  return ctx;
}

const emptyAccess = createAccessContext(computed<readonly string[]>(() => []));

export function useAccess(): AccessContext {
  return inject(ACCESS_KEY, emptyAccess);
}
