// Единая утилита форматирования дат в часовом поясе университета (по умолчанию Asia/Ashgabat, UTC+5).
// Все даты на сервере хранятся в UTC и показываются пользователю в местном времени (CLAUDE.md, ADR 0015).
export const ASHGABAT_TZ = 'Asia/Ashgabat';

let activeTimezone = ASHGABAT_TZ;

export function getActiveTimezone(): string {
  return activeTimezone;
}

export function setActiveTimezone(tz: string): void {
  const trimmed = tz.trim();
  if (!trimmed) {
    activeTimezone = ASHGABAT_TZ;
    return;
  }
  try {
    new Intl.DateTimeFormat('en-CA', { timeZone: trimmed });
    activeTimezone = trimmed;
  } catch {
    activeTimezone = ASHGABAT_TZ;
  }
}

export function formatAshgabatDate(iso: string, locale = 'ru-RU'): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale, {
    timeZone: activeTimezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(date);
}

export function formatAshgabatDateTime(iso: string, locale = 'ru-RU'): string {
  const date = new Date(iso);
  if (Number.isNaN(date.getTime())) return iso;
  return new Intl.DateTimeFormat(locale, {
    timeZone: activeTimezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date);
}

export function todayAshgabatISO(now: Date = new Date()): string {
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: activeTimezone,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).formatToParts(now);

  const year = parts.find((p) => p.type === 'year')?.value ?? '2026';
  const month = parts.find((p) => p.type === 'month')?.value ?? '01';
  const day = parts.find((p) => p.type === 'day')?.value ?? '01';
  return `${year}-${month}-${day}`;
}

export function shiftAshgabatDaysISO(deltaDays: number, now: Date = new Date()): string {
  const todayISO = todayAshgabatISO(now);
  const [yStr, mStr, dStr] = todayISO.split('-');
  const base = new Date(Date.UTC(Number(yStr), Number(mStr) - 1, Number(dStr) + deltaDays));
  return base.toISOString().slice(0, 10);
}
