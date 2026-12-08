import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import type { StudentRemovalReason } from '@/entities/settings';
import type { Student } from '@/entities/student';

import DeleteStudentDialog from './DeleteStudentDialog.vue';

const mockListReasons = vi.fn<() => StudentRemovalReason[]>();
const mockDeleteStudent = vi.fn();

vi.mock('@/entities/settings', () => ({
  useStudentRemovalReasonsQuery: () => ({
    isPending: { value: false },
    data: { value: mockListReasons() },
  }),
}));

vi.mock('@/entities/student', () => ({
  useDeleteStudentMutation: () => ({
    isPending: { value: false },
    mutate: (params: unknown, opts?: { onSuccess?: () => void; onError?: () => void }): void => {
      mockDeleteStudent(params);
      opts?.onSuccess?.();
    },
  }),
}));

const sampleStudent: Student = {
  id: 'st-1',
  full_name: 'Amanow Aman',
  student_card_number: 'ST-2026-01',
  group_id: 'grp-1',
  is_group_leader: false,
  status: 'studying',
  is_active: true,
};

describe('DeleteStudentDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockListReasons.mockReturnValue([
      {
        id: 'r-mistake',
        code: 'added_by_mistake',
        name: 'Ошибочно добавлен',
        requires_comment: false,
        sort_order: 10,
      },
      {
        id: 'r-order',
        code: 'academic_failure',
        name: 'Академическая неуспеваемость',
        requires_comment: true,
        sort_order: 30,
      },
    ]);
  });

  it('требует комментарий при выбранной причине с requires_comment и вызывает окончательное удаление', async () => {
    const qc = new QueryClient();
    const wrapper = mount(DeleteStudentDialog, {
      props: { open: true, student: sampleStudent },
      global: {
        plugins: [[VueQueryPlugin, { queryClient: qc }]],
        stubs: {
          UiDialog: { template: '<div><slot /><slot name="footer" /></div>' },
          UiSelect: {
            props: ['modelValue', 'options'],
            emits: ['update:modelValue'],
            template:
              '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"><option v-for="o in options" :key="o.value" :value="o.value">{{ o.label }}</option></select>',
          },
        },
      },
    });
    await flushPromises();

    const buttons = wrapper.findAll('button');
    const confirmBtn = buttons[buttons.length - 1];
    expect(confirmBtn?.attributes('disabled')).toBeDefined();

    await wrapper.find('select').setValue('r-order');
    await flushPromises();
    expect(confirmBtn?.attributes('disabled')).toBeDefined();

    await wrapper.find('input').setValue('Buýruk №42');
    await flushPromises();
    expect(confirmBtn?.attributes('disabled')).toBeUndefined();

    await confirmBtn?.trigger('click');
    await flushPromises();

    expect(mockDeleteStudent).toHaveBeenCalledWith({
      id: 'st-1',
      reason_id: 'r-order',
      comment: 'Buýruk №42',
    });
    expect(wrapper.emitted('deleted')).toHaveLength(1);
    expect(wrapper.emitted('update:open')).toEqual([[false]]);
  });
});
