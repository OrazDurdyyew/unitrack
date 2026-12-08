import { formatAshgabatDate } from '@/shared/lib/date';

import type { CustomField } from '../api/settings';

export function formatCustomFieldValue(
  field: CustomField,
  raw: unknown,
  yesLabel: string,
  noLabel: string,
): string {
  if (raw === undefined || raw === null) return '—';
  if (field.field_type === 'boolean') {
    if (typeof raw !== 'boolean') return '—';
    return raw ? yesLabel : noLabel;
  }
  if (field.field_type === 'date' && typeof raw === 'string' && raw.trim() !== '') {
    return formatAshgabatDate(raw);
  }
  if (typeof raw === 'string') {
    const trimmed = raw.trim();
    return trimmed || '—';
  }
  if (typeof raw === 'number' || typeof raw === 'boolean') {
    return String(raw);
  }
  return '—';
}
