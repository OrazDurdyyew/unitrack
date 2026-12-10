import { defineComponent } from 'vue';
import { mount } from '@vue/test-utils';
import { describe, expect, it } from 'vitest';
import { useI18n } from 'vue-i18n';

import { useLocalizer } from './index';

function mountWithLocalizer(locale: 'tk' | 'ru') {
  const Harness = defineComponent({
    setup() {
      const i18n = useI18n();
      i18n.locale.value = locale;
      return useLocalizer();
    },
    template: '<div />',
  });
  return mount(Harness).vm;
}

describe('useLocalizer', () => {
  it('переводит ошибки импорта, поля, валидации и уведомления на туркменский язык', () => {
    const loc = mountWithLocalizer('tk');

    expect(loc.localizeImportField('student_card_number')).toBe('Şahadatnama belgisi');
    expect(loc.localizeImportField('group_name')).toBe('Topar');
    expect(loc.localizeImportError('отсутствует обязательный столбец')).toBe('hökmany sütün ýok');
    expect(loc.localizeImportError('[25_adamyn_sanawy.docx] группа не найдена: YK-999')).toBe(
      '[25_adamyn_sanawy.docx] topar tapylmady: YK-999',
    );

    expect(
      loc.localizeServerError(
        'ошибка валидации: внеплановые отчёты отключены в настройках университета',
      ),
    ).toBe('Uniwersitetiň sazlamalarynda meýilnamadan daşary barlaglar öçürilen.');

    expect(
      loc.localizeNotificationTitle('change_request_resolved', 'Запрос на изменение утверждён'),
    ).toBe('Üýtgetme haýyşy tassyklandy');
    expect(loc.localizeNotificationBody('YK-101 — Утреннее построение')).toBe(
      'YK-101 — Irki nyzam',
    );
    expect(loc.localizeNotificationBody('Изменения применены к отчёту')).toBe(
      'Üýtgeşmeler hasabata girizildi',
    );
  });

  it('переводит ошибки импорта, поля, валидации и уведомления на русский язык', () => {
    const loc = mountWithLocalizer('ru');

    expect(loc.localizeImportField('student_card_number')).toBe('Номер студ. билета');
    expect(loc.localizeImportError('отсутствует обязательный столбец')).toBe(
      'отсутствует обязательный столбец',
    );
    expect(
      loc.localizeServerError('ошибка валидации: для данного типа отчёта обязательно название'),
    ).toBe('Для данного типа отчёта обязательно название.');
    expect(loc.localizeNotificationBody('Запрос ожидает рассмотрения более 5 дней')).toBe(
      'Запрос ожидает рассмотрения более 5 дн.',
    );
  });
});
