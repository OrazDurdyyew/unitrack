import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';

import AppShellBackButton from './AppShellBackButton.vue';
import {
  applyRouteToStack,
  isPublicPath,
  resolveFallbackParent,
  resolvePathLabelKey,
  stripQueryAndHash,
} from './back-navigation';

describe('back-navigation helpers', () => {
  it('нормализует путь без query и hash и определяет публичные страницы', () => {
    expect(stripQueryAndHash('/groups?faculty_id=123#top')).toBe('/groups');
    expect(stripQueryAndHash('')).toBe('/');
    expect(isPublicPath('/login')).toBe(true);
    expect(isPublicPath('/login?redirect=/reports')).toBe(true);
    expect(isPublicPath('/reports')).toBe(false);
  });

  it('строит пошаговый стек переходов без дублей и сбрасывает его на главной', () => {
    let stack: string[] = [];
    stack = applyRouteToStack(stack, '/');
    stack = applyRouteToStack(stack, '/groups');
    stack = applyRouteToStack(stack, '/groups?faculty_id=fac-1');
    stack = applyRouteToStack(stack, '/groups/grp-1');
    stack = applyRouteToStack(stack, '/students/stu-1');

    expect(stack).toEqual(['/', '/groups?faculty_id=fac-1', '/groups/grp-1', '/students/stu-1']);

    // Возврат браузером назад удаляет верхний шаг.
    stack = applyRouteToStack(stack, '/groups/grp-1');
    expect(stack).toEqual(['/', '/groups?faculty_id=fac-1', '/groups/grp-1']);

    // Главная страница сбрасывает цепочку.
    stack = applyRouteToStack(stack, '/');
    expect(stack).toEqual(['/']);

    // Страница входа не попадает в стек.
    stack = applyRouteToStack(stack, '/login');
    expect(stack).toEqual(['/']);
  });

  it('возвращает родительский маршрут и ключ названия для прямых открытий', () => {
    expect(resolveFallbackParent('/')).toBeNull();
    expect(resolveFallbackParent('/groups/123')).toBe('/groups');
    expect(resolveFallbackParent('/students/456')).toBe('/students');
    expect(resolveFallbackParent('/reports/789')).toBe('/reports');
    expect(resolveFallbackParent('/dormitory-check')).toBe('/');

    expect(resolvePathLabelKey('/')).toBe('nav.home');
    expect(resolvePathLabelKey('/groups?faculty_id=1')).toBe('nav.groups');
    expect(resolvePathLabelKey('/groups/123')).toBe('common.entityTypes.study_group');
    expect(resolvePathLabelKey('/dormitory-check')).toBe('nav.dormitoryCheck');
  });
});

describe('AppShellBackButton', () => {
  it('показывает метку целевой страницы на десктопе и скрывает её в compact-режиме', async () => {
    const desktopWrapper = mount(AppShellBackButton, {
      props: { targetLabel: 'Группы' },
    });

    expect(desktopWrapper.text()).toContain('Назад');
    expect(desktopWrapper.text()).toContain('Группы');
    expect(desktopWrapper.attributes('aria-label')).toBe('Назад: Группы');

    await desktopWrapper.trigger('click');
    expect(desktopWrapper.emitted('click')).toHaveLength(1);

    const compactWrapper = mount(AppShellBackButton, {
      props: { targetLabel: 'Группы', compact: true },
    });

    expect(compactWrapper.classes()).toContain('app-back-btn--compact');
    expect(compactWrapper.text()).not.toContain('Группы');
    expect(compactWrapper.attributes('aria-label')).toBe('Назад: Группы');
  });
});
