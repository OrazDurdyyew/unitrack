import { flushPromises, mount } from '@vue/test-utils';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ref } from 'vue';

import type * as SessionModule from '@/entities/session';
import { AuthApiError } from '@/entities/session';

import LoginPage from './LoginPage.vue';

const mockLogin = vi.fn();
const mockReplace = vi.fn();
const mockQuery: Record<string, string | undefined> = {};
const mockInstitutionData = ref<
  | { logo_url?: string | null; institution_short_name?: string; institution_name?: string }
  | undefined
>(undefined);

vi.mock('@/entities/session', async () => {
  const actual = await vi.importActual<typeof SessionModule>('@/entities/session');
  return {
    ...actual,
    useSessionStore: () => ({
      login: mockLogin,
    }),
  };
});

vi.mock('@/entities/settings', () => ({
  resolveInstitutionLogoUrl: (url: string | null | undefined) => url ?? null,
  useInstitutionSettingsQuery: () => ({ data: mockInstitutionData }),
}));

vi.mock('vue-router', () => ({
  useRouter: () => ({ replace: mockReplace }),
  useRoute: () => ({ query: mockQuery }),
}));

describe('LoginPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    delete mockQuery.redirect;
    mockInstitutionData.value = undefined;
  });

  it('показывает ошибки валидации при пустых полях', async () => {
    const wrapper = mount(LoginPage);
    await wrapper.find('form').trigger('submit');

    expect(mockLogin).not.toHaveBeenCalled();
    expect(wrapper.findAll('.ui-text-field__error')).toHaveLength(2);
  });

  it('выполняет вход и перенаправляет на целевой маршрут', async () => {
    mockQuery.redirect = '/reports';
    mockLogin.mockResolvedValue(undefined);

    const wrapper = mount(LoginPage);
    const inputs = wrapper.findAll('input');
    await inputs[0]?.setValue('dean');
    await inputs[1]?.setValue('password123');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(mockLogin).toHaveBeenCalledWith({ username: 'dean', password: 'password123' });
    expect(mockReplace).toHaveBeenCalledWith('/reports');
  });

  it('показывает сообщение при неверных учётных данных', async () => {
    mockLogin.mockRejectedValue(new AuthApiError(401, 'invalid_credentials'));

    const wrapper = mount(LoginPage);
    const inputs = wrapper.findAll('input');
    await inputs[0]?.setValue('dean');
    await inputs[1]?.setValue('wrong');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(wrapper.find('[role="alert"]').exists()).toBe(true);
    expect(mockReplace).not.toHaveBeenCalled();
  });

  it('показывает логотип университета при наличии logo_url', () => {
    mockInstitutionData.value = {
      institution_short_name: 'TDU',
      institution_name: 'Türkmen döwlet uniwersiteti',
      logo_url: '/api/v1/settings/institution/logo?v=123',
    };

    const wrapper = mount(LoginPage);
    const img = wrapper.find('img.login-page__logo');
    expect(img.exists()).toBe(true);
    expect(img.attributes('src')).toBe('/api/v1/settings/institution/logo?v=123');
    expect(wrapper.find('.login-page__mark').exists()).toBe(false);
  });
});
