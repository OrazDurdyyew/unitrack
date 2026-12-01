import { describe, expect, it } from 'vitest';

import { buildCSV } from './csv';

describe('shared/lib/export/csv', () => {
  it('формирует UTF-8 BOM и экранирует кавычки и запятые', () => {
    const csv = buildCSV(
      ['Факультет', 'Посещаемость'],
      [
        ['Экономика, финансы', '96.5%'],
        ['Факультет "А"', 100],
      ],
    );

    expect(csv.startsWith('\uFEFF')).toBe(true);
    expect(csv).toContain('"Экономика, финансы",96.5%');
    expect(csv).toContain('"Факультет ""А""",100');
  });
});
