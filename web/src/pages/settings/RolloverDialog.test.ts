import { flushPromises, mount } from '@vue/test-utils';
import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import RolloverDialog from './RolloverDialog.vue';

const mockPreviewMutate = vi.fn();
const mockRolloverMutate = vi.fn();

vi.mock('@/entities/structure', () => ({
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
          max_course: 5,
          items: [
            {
              group_id: 'g1',
              faculty_name: 'Economics',
              current_name: 'YK-201',
              proposed_name: 'YK-301',
              current_course: 2,
              next_course: 3,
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
      { academic_year_id: 'y2', max_course: 5 },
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
        max_course: 5,
        overrides: [{ group_id: 'g1', new_name: 'YK-301-SP' }],
      },
      expect.any(Object),
    );
    expect(wrapper.emitted('done')).toHaveLength(1);
  });
});
