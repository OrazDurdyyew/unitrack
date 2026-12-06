import { describe, expect, it } from 'vitest';

import {
  ASHGABAT_TZ,
  formatAshgabatDateTime,
  getActiveTimezone,
  setActiveTimezone,
  todayAshgabatISO,
} from './ashgabat';

describe('shared/lib/date', () => {
  it('переводит UTC-дату в часовой пояс Asia/Ashgabat (+05:00)', () => {
    setActiveTimezone(ASHGABAT_TZ);
    const formatted = formatAshgabatDateTime('2026-11-09T20:30:00Z', 'ru-RU');
    expect(formatted).toContain('10.11.2026');
    expect(formatted).toContain('01:30');
  });

  it('возвращает дату YYYY-MM-DD в часовом поясе Asia/Ashgabat', () => {
    setActiveTimezone(ASHGABAT_TZ);
    const iso = todayAshgabatISO(new Date('2026-11-09T20:00:00Z'));
    expect(iso).toBe('2026-11-10');
  });

  it('поддерживает смену активного часового пояса с откатом при некорректном значении', () => {
    setActiveTimezone('UTC');
    expect(getActiveTimezone()).toBe('UTC');
    expect(todayAshgabatISO(new Date('2026-11-09T20:00:00Z'))).toBe('2026-11-09');

    setActiveTimezone('Invalid/Timezone');
    expect(getActiveTimezone()).toBe(ASHGABAT_TZ);
  });
});
