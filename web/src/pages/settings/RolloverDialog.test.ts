import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import RolloverDialog from './RolloverDialog.vue';

const mockCreateYearMutate = vi.fn();
const mockPreviewMutate = vi.fn();
const mockRolloverMutate = vi.fn();

vi.mock('@/entities/structure', () => ({
  useCreateAcademicYearMutation: () => ({
    mutate: mockCreateYearMutate,
    reset: vi.fn(),
    isPending: ref(false),
    isError: ref(false),
  }),
  usePreviewRolloverMutation: () => ({
    mutate: mockPreviewMutate,
    reset: vi.fn(),
    isPending: ref(false),
    isError: ref(false),
  }),
  useRolloverAcademicYearMutation: () => ({
    mutate: mockRolloverMutate,
    reset: vi.fn(),
    isPending: ref(false),
    isError: ref(false),
  }),
}));

vi.mock('@/shared/lib/localizer', () => ({
  useLocalizer: () => ({ localizeFaculty: (name: string) => name }),
}));

describe('RolloverDialog', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  const years = [
    {
      id: 'y1',
      name: '2026/2027',
      start_year: 2026,
      starts_at: '2026-09-01',
      ends_at: '2027-06-30',
      is_current: true,
    },
    {
      id: 'y2',
      name: '2027/2028',
      start_year: 2027,
      starts_at: '2027-09-01',
      ends_at: '2028-06-30',
      is_current: false,
    },
  ];

  it('выполняет предпросмотр, блокирует конфликт и отправляет overrides после ручной правки', async () => {
    mockPreviewMutate.mockImplementation(
      (_payload, opts: { onSuccess: (res: unknown) => void }) => {
        opts.onSuccess({
          academic_year_id: 'y2',
          academic_year_name: '2027/2028',
          max_course: 0,
          items: [
            {
              group_id: 'g1',
              faculty_name: 'Economics',
              current_name: 'YK-201',
              proposed_name: 'YK-301',
              current_course: 2,
              next_course: 3,
              duration_years: 4,
              action: 'promote',
              students_count: 25,
              has_conflict: true,
            },
          ],
        });
      },
    );

    mockRolloverMutate.mockImplementation(
      (_payload, opts: { onSuccess: (res: unknown) => void }) => {
        opts.onSuccess({
          academic_year_id: 'y2',
          academic_year_name: '2027/2028',
          groups_promoted: 1,
          groups_graduated: 0,
          students_graduated: 0,
        });
      },
    );

    const wrapper = mount(RolloverDialog, {
      props: { open: true, years },
      global: {
        stubs: {
          UiDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        },
      },
    });

    const buttonsBefore = wrapper.findAll('button');
    const previewBtn = buttonsBefore[buttonsBefore.length - 1];
    await previewBtn?.trigger('click');
    await flushPromises();

    expect(mockPreviewMutate).toHaveBeenCalledWith(
      { academic_year_id: 'y2', max_course: null },
      expect.any(Object),
    );

    const confirmButtons = wrapper.findAll('button');
    const confirmBtn = confirmButtons[confirmButtons.length - 1];
    expect((confirmBtn?.element as HTMLButtonElement).disabled).toBe(true);

    const nameInput = wrapper.find('.rollover-dialog__name-input');
    await nameInput.setValue('YK-301-SP');
    await flushPromises();

    expect((confirmBtn?.element as HTMLButtonElement).disabled).toBe(false);
    await confirmBtn?.trigger('click');
    await flushPromises();

    expect(mockRolloverMutate).toHaveBeenCalledWith(
      {
        academic_year_id: 'y2',
        max_course: null,
        overrides: [{ group_id: 'g1', new_name: 'YK-301-SP' }],
      },
      expect.any(Object),
    );
    expect(wrapper.emitted('done')).toHaveLength(1);
  });

  it('отправляет group_ids и action_overrides при выборочном переводе и смене действия', async () => {
    mockPreviewMutate.mockImplementation(
      (_payload, opts: { onSuccess: (res: unknown) => void }) => {
        opts.onSuccess({
          academic_year_id: 'y2',
          academic_year_name: '2027/2028',
          max_course: 0,
          items: [
            {
              group_id: 'g1',
              faculty_name: 'Economics',
              current_name: 'YK-201',
              proposed_name: 'YK-301',
              current_course: 2,
              next_course: 3,
              duration_years: 4,
              action: 'promote',
              students_count: 25,
              has_conflict: false,
            },
            {
              group_id: 'g2',
              faculty_name: 'IT',
              current_name: 'IT-101',
              proposed_name: 'IT-201',
              current_course: 1,
              next_course: 2,
              duration_years: 5,
              action: 'promote',
              students_count: 20,
              has_conflict: false,
            },
          ],
        });
      },
    );

    mockRolloverMutate.mockImplementation(
      (_payload, opts: { onSuccess: (res: unknown) => void }) => {
        opts.onSuccess({
          academic_year_id: 'y2',
          academic_year_name: '2027/2028',
          groups_promoted: 0,
          groups_graduated: 1,
          students_graduated: 25,
        });
      },
    );

    const wrapper = mount(RolloverDialog, {
      props: { open: true, years },
      global: {
        stubs: {
          UiDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        },
      },
    });

    const buttonsBefore = wrapper.findAll('button');
    await buttonsBefore[buttonsBefore.length - 1]?.trigger('click');
    await flushPromises();

    // Переключаем действие g1 на «graduate» и снимаем чекбокс со второй группы (g2).
    const actionSelects = wrapper.findAll('.rollover-dialog__action-select');
    await actionSelects[0]?.setValue('graduate');
    const rowCheckboxes = wrapper.findAll('tbody input[type="checkbox"]');
    expect(rowCheckboxes).toHaveLength(2);
    await rowCheckboxes[1]?.trigger('change');
    await flushPromises();

    const confirmButtons = wrapper.findAll('button');
    await confirmButtons[confirmButtons.length - 1]?.trigger('click');
    await flushPromises();

    expect(mockRolloverMutate).toHaveBeenCalledWith(
      {
        academic_year_id: 'y2',
        max_course: null,
        action_overrides: [{ group_id: 'g1', action: 'graduate' }],
        group_ids: ['g1'],
      },
      expect.any(Object),
    );
  });
});
