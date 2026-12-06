import { mount } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { ref } from 'vue';
import { beforeEach, describe, expect, it, vi } from 'vitest';

import HomePage from './HomePage.vue';

const state = {
  data: ref<{ version: string } | undefined>(undefined),
  isError: ref(false),
  isPending: ref(false),
};

const analyticsData = ref<
  | {
      attendance_percent: number;
      absent_count: number;
      late_count: number;
      pending_approval_count: number;
      missing_reports_count: number;
    }
  | undefined
>(undefined);

const reportsData = ref<{
  items: {
    id: string;
    group_name: string;
    report_type_name: string;
    report_date: string;
    present_count: number;
    total_count: number;
    status: 'draft' | 'at_dean' | 'at_rectorate' | 'approved' | 'returned';
  }[];
}>({ items: [] });

vi.mock('@/entities/system', () => ({
  useHealthQuery: () => state,
}));

vi.mock('@/entities/analytics', () => ({
  useTodayAnalyticsQuery: () => ({ data: analyticsData, isPending: ref(false) }),
}));

vi.mock('@/entities/report', () => ({
  useReportsPageQuery: () => ({ data: reportsData, isPending: ref(false) }),
  useReportTypesQuery: () => ({ data: ref([]) }),
  useCreateReportMutation: () => ({
    isPending: ref(false),
    isError: ref(false),
    error: ref(null),
    reset: vi.fn(),
    mutate: vi.fn(),
  }),
}));

vi.mock('@/entities/settings', () => ({
  useInstitutionSettingsQuery: () => ({ data: ref(undefined) }),
  useManageReportTypesQuery: () => ({ data: ref([]) }),
}));

vi.mock('@/entities/structure', () => ({
  useStudyGroupsQuery: () => ({ data: ref([]) }),
}));

vi.mock('@/shared/lib/access', () => ({
  useAccess: () => ({ can: () => true }),
}));

vi.mock('vue-router', () => ({
  RouterLink: { template: '<a><slot /></a>' },
  useRouter: () => ({ push: vi.fn() }),
}));

describe('HomePage', () => {
  beforeEach(() => {
    setActivePinia(createPinia());
    analyticsData.value = undefined;
    reportsData.value = { items: [] };
  });

  it('показывает версию сервера при успехе', () => {
    state.data.value = { version: '0.1.0' };
    state.isError.value = false;
    const w = mount(HomePage);
    expect(w.text()).toContain('0.1.0');
    expect(w.find('.ui-status--ok').exists()).toBe(true);
  });

  it('показывает статус danger при ошибке', () => {
    state.data.value = undefined;
    state.isError.value = true;
    const w = mount(HomePage);
    expect(w.find('.ui-status--danger').exists()).toBe(true);
  });

  it('отображает KPI и очередь отчётов при наличии прав', () => {
    state.data.value = { version: '0.1.0' };
    state.isError.value = false;
    analyticsData.value = {
      attendance_percent: 92.5,
      absent_count: 3,
      late_count: 1,
      pending_approval_count: 2,
      missing_reports_count: 1,
    };
    reportsData.value = {
      items: [
        {
          id: 'rep-1',
          group_name: 'YK-101',
          report_type_name: 'morning_lineup',
          report_date: '2026-12-04',
          present_count: 24,
          total_count: 25,
          status: 'at_dean',
        },
      ],
    };
    const w = mount(HomePage);
    expect(w.text()).toContain('92.5%');
    expect(w.text()).toContain('YK-101');
    expect(w.text()).toContain('24/25');
  });
});
