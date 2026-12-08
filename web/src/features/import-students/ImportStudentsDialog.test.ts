import { QueryClient, VueQueryPlugin } from '@tanstack/vue-query';
import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import ImportStudentsDialog from './ImportStudentsDialog.vue';

const mockPostFormData = vi.fn();
const mockDownloadCSV = vi.fn();

vi.mock('@/entities/structure', () => ({
  useStudyGroupsQuery: () => ({
    data: { value: [{ id: 'grp-yk-101', name: 'YK-101' }] },
  }),
}));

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

  it('фильтрует папку Excel/Word, отправляет dormitory_id и file_path, отображает обновления', async () => {
    mockPostFormData.mockImplementation((url: string) => {
      if (url.endsWith('/preview')) {
        return Promise.resolve({
          kind: 'students',
          total_rows: 5,
          valid_rows: 5,
          update_rows: 3,
          files_processed: 2,
          errors: [],
        });
      }
      return Promise.resolve({
        created_count: 2,
        updated_count: 3,
        skipped_count: 0,
        errors: [],
      });
    });

    const qc = new QueryClient();
    const wrapper = mount(ImportStudentsDialog, {
      props: {
        open: true,
        kind: 'students',
        defaultDormitoryId: 'dorm-1',
        defaultDormitoryName: 'Ýatakhana №1',
      },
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

    await wrapper.find('select').setValue('grp-yk-101');
    const roomInput = wrapper.find('input[type="text"]');
    await roomInput.setValue('204');

    const makeFolderFile = (name: string, relPath: string): File => {
      const f = new File(['dummy'], name, { type: 'application/octet-stream' });
      Object.defineProperty(f, 'webkitRelativePath', { value: relPath, configurable: true });
      return f;
    };

    const folderInput = wrapper.findAll('input[type="file"]')[1];
    if (!folderInput) {
      throw new Error('folder input not found');
    }
    Object.defineProperty(folderInput.element, 'files', {
      value: [
        makeFolderFile('YK-101.docx', 'Dorm1/YK-101.docx'),
        makeFolderFile('Otag 204.xlsx', 'Dorm1/Otag 204.xlsx'),
        makeFolderFile('~$temp.docx', 'Dorm1/~$temp.docx'),
        makeFolderFile('readme.txt', 'Dorm1/readme.txt'),
      ],
      configurable: true,
    });
    await folderInput.trigger('change');

    expect(wrapper.text()).toContain('Dorm1/YK-101.docx');
    expect(wrapper.text()).toContain('Dorm1/Otag 204.xlsx');
    expect(wrapper.text()).not.toContain('~$temp.docx');
    expect(wrapper.text()).not.toContain('readme.txt');

    const buttonsStep1 = wrapper.findAll('button');
    await buttonsStep1[buttonsStep1.length - 1]?.trigger('click');
    await flushPromises();

    expect(mockPostFormData).toHaveBeenCalledWith(
      '/imports/students/preview',
      expect.any(FormData),
    );
    const previewFd = mockPostFormData.mock.calls[0]?.[1] as FormData;
    expect(previewFd.getAll('file')).toHaveLength(2);
    expect(previewFd.getAll('file_path')).toEqual(['Dorm1/YK-101.docx', 'Dorm1/Otag 204.xlsx']);
    expect(previewFd.get('group_id')).toBe('grp-yk-101');
    expect(previewFd.get('dormitory_id')).toBe('dorm-1');
    expect(previewFd.get('default_room')).toBe('204');
    expect(wrapper.text()).toContain('3');

    const buttonsStep2 = wrapper.findAll('button');
    await buttonsStep2[buttonsStep2.length - 1]?.trigger('click');
    await flushPromises();

    expect(wrapper.emitted('applied')).toEqual([
      [{ createdCount: 2, updatedCount: 3, skippedCount: 0 }],
    ]);
  });
});
