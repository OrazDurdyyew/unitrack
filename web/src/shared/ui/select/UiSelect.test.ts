import { defineComponent, h } from 'vue';
import { mount } from '@vue/test-utils';
import { describe, expect, it, vi } from 'vitest';

import UiSelect from './UiSelect.vue';

let capturedContentProps: Record<string, unknown> | null = null;

vi.mock('reka-ui', () => {
  const Pass = (name: string) =>
    defineComponent({
      name,
      inheritAttrs: false,
      props: {
        modelValue: { type: String, default: undefined },
        bodyLock: { type: Boolean, default: undefined },
        collisionPadding: { type: Number, default: undefined },
        position: { type: String, default: undefined },
        side: { type: String, default: undefined },
        sideOffset: { type: Number, default: undefined },
      },
      emits: ['update:modelValue'],
      setup(props, { attrs, emit, slots }) {
        if (name === 'SelectContent') {
          capturedContentProps = {
            bodyLock: props.bodyLock,
            collisionPadding: props.collisionPadding,
            position: props.position,
            side: props.side,
            sideOffset: props.sideOffset,
          };
        }
        return () =>
          h('div', { 'data-mock': name, ...attrs }, [
            name === 'SelectRoot'
              ? h('button', {
                  type: 'button',
                  'data-testid': 'select-empty-option',
                  onClick: () => {
                    emit('update:modelValue', '__UI_SELECT_EMPTY__');
                  },
                })
              : null,
            slots.default?.(),
          ]);
      },
    });

  return {
    SelectRoot: Pass('SelectRoot'),
    SelectTrigger: Pass('SelectTrigger'),
    SelectValue: Pass('SelectValue'),
    SelectPortal: Pass('SelectPortal'),
    SelectContent: Pass('SelectContent'),
    SelectScrollUpButton: Pass('SelectScrollUpButton'),
    SelectScrollDownButton: Pass('SelectScrollDownButton'),
    SelectViewport: Pass('SelectViewport'),
    SelectItem: Pass('SelectItem'),
    SelectItemText: Pass('SelectItemText'),
    SelectItemIndicator: Pass('SelectItemIndicator'),
  };
});

describe('UiSelect', () => {
  it('передаёт bodyLock=false, collisionPadding и преобразует пустое значение sentinel обратно в ""', async () => {
    const wrapper = mount(UiSelect<string>, {
      props: {
        label: 'Fakultet',
        modelValue: 'f1',
        options: [
          { value: '', label: 'Ählisi' },
          { value: 'f1', label: 'IT' },
        ],
      },
    });

    expect(wrapper.find('.ui-select__label').text()).toBe('Fakultet');
    expect(capturedContentProps).toEqual({
      bodyLock: false,
      collisionPadding: 12,
      position: 'popper',
      side: 'bottom',
      sideOffset: 4,
    });

    const root = wrapper.findComponent({ name: 'SelectRoot' });
    expect(root.props('modelValue')).toBe('f1');

    await wrapper.find('[data-testid="select-empty-option"]').trigger('click');
    expect(wrapper.emitted('update:modelValue')).toEqual([['']]);
  });
});
