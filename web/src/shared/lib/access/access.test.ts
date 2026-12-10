/* eslint-disable vue/one-component-per-file */
import { mount } from '@vue/test-utils';
import { computed, defineComponent, ref } from 'vue';
import { describe, expect, it } from 'vitest';

import { hasAnyPermission, hasPermission, provideAccess, useAccess } from './access';

describe('shared/lib/access', () => {
  it('проверяет наличие отдельного разрешения', () => {
    expect(hasPermission(['reports:create', 'students:read'], 'reports:create')).toBe(true);
    expect(hasPermission(['reports:create'], 'users:write')).toBe(false);
    expect(hasPermission(undefined, 'reports:create')).toBe(false);
  });

  it('проверяет наличие хотя бы одного разрешения из списка', () => {
    expect(hasAnyPermission(['students:read'], ['users:write', 'students:read'])).toBe(true);
    expect(hasAnyPermission(['students:read'], ['users:write', 'audit:read'])).toBe(false);
    expect(hasAnyPermission(['students:read'], [])).toBe(false);
  });

  it('реактивно обновляет useAccess через provideAccess', async () => {
    const perms = ref<string[]>(['reports:read']);

    const Child = defineComponent({
      setup() {
        const { can } = useAccess();
        return { can };
      },
      template: '<div>{{ can("reports:create") ? "yes" : "no" }}</div>',
    });

    const Parent = defineComponent({
      components: { Child },
      setup() {
        provideAccess(computed(() => perms.value));
      },
      template: '<Child />',
    });

    const wrapper = mount(Parent);
    expect(wrapper.text()).toBe('no');

    perms.value = ['reports:read', 'reports:create'];
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toBe('yes');
  });

  it('возвращает пустые права вне провайдера', () => {
    const Standalone = defineComponent({
      setup() {
        const { can } = useAccess();
        return { can };
      },
      template: '<div>{{ can("reports:read") ? "yes" : "no" }}</div>',
    });

    const wrapper = mount(Standalone);
    expect(wrapper.text()).toBe('no');
  });
});
