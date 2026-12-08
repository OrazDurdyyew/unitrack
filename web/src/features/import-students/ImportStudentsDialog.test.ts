import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import ImportStudentsDialog from './ImportStudentsDialog.vue';

const mockPostFormData = vi.fn();
const mockDownloadCSV = vi.fn();

vi.mock('@/shared/api', () => ({
  downloadBinary: vi.fn(),
  postFormData: (path: string, formData: FormData): Promise<unknown> =>
    mockPostFormData(path, formData) as Promise<unknown>,
}));

vi.mock('@/shared/lib/export', () => ({
  buildCSV: (headers: string[], rows: string[][]) =>
    `${headers.join(',')}\n${rows.map((r) => r.join(',')).join('\n')}`,
  downloadCSV: (filename: string, csvContent: string): void => {
    mockDownloadCSV(filename, csvContent);
  },
}));

describe('ImportStudentsDialog (users credentials)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('остаётся открытым при получении временных паролей и выгружает CSV', async () => {
    mockPostFormData.mockImplementation((url: string) => {
      if (url.endsWith('/preview')) {
        return Promise.resolve({ total_rows: 1, valid_rows: 1, errors: [] });
      }
      return Promise.resolve({
        created_count: 1,
        skipped_count: 0,
        errors: [],
        created_credentials: [
          {
            username: 'teacher_new',
            full_name: 'Amanow Aman',
            role: 'teacher',
            faculty_code: 'ECON',
            temporary_password: 'TempPass#2026',
          },
        ],
      });
    });

    const qc = new QueryClient();
    const wrapper = mount(ImportStudentsDialog, {
      props: { open: true, kind: 'users' },
      global: {
        plugins: [[VueQueryPlugin, { queryClient: qc }]],
        stubs: {
          UiDialog: { template: '<div><slot /><slot name="footer" /></div>' },
        },
      },
    });

    const inputEl = wrapper.find('input[type="file"]').element as HTMLInputElement;
    const file = new File(['username,full_name,role\nteacher_new,Amanow Aman,teacher'], 'u.csv', {
      type: 'text/csv',
    });
    Object.defineProperty(inputEl, 'files', { value: [file], configurable: true });
    await wrapper.find('input[type="file"]').trigger('change');

    const buttonsStep1 = wrapper.findAll('button');
    await buttonsStep1[buttonsStep1.length - 1]?.trigger('click');
    await flushPromises();

    const buttonsStep2 = wrapper.findAll('button');
    await buttonsStep2[buttonsStep2.length - 1]?.trigger('click');
    await flushPromises();

    expect(wrapper.emitted('update:open')).toBeUndefined();
    expect(wrapper.text()).toContain('teacher_new');
    expect(wrapper.text()).toContain('TempPass#2026');

    const credsButtons = wrapper.findAll('button');
    await credsButtons[0]?.trigger('click');

    expect(mockDownloadCSV).toHaveBeenCalledWith(
      expect.stringMatching(/^unitrack-users-credentials-\d{4}-\d{2}-\d{2}\.csv$/),
      expect.stringContaining('TempPass#2026'),
    );
  });
});
