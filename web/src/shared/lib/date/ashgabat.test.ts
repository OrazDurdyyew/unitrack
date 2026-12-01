import { describe, expect, it } from 'vitest';

import { formatAshgabatDateTime, todayAshgabatISO } from './ashgabat';

describe('shared/lib/date', () => {
  it('переводит UTC-дату в часовой пояс Asia/Ashgabat (+05:00)', () => {
    const formatted = formatAshgabatDateTime('2026-11-09T20:30:00Z', 'ru-RU');
    expect(formatted).toContain('10.11.2026');
    expect(formatted).toContain('01:30');
  });

  it('возвращает дату YYYY-MM-DD в часовом поясе Asia/Ashgabat', () => {
    const iso = todayAshgabatISO(new Date('2026-11-09T20:00:00Z'));
    expect(iso).toBe('2026-11-10');
  });
});
