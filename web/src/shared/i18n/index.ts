import ru from './ru.json';
import tk from './tk.json';

export const messages = { ru, tk } as const;
export type MessageSchema = typeof ru;
export const defaultLocale = 'ru';
export const supportedLocales = ['ru', 'tk'] as const;
export type Locale = (typeof supportedLocales)[number];

const LOCALE_STORAGE_KEY = 'unitrack_locale';

export function readStoredLocale(): Locale | null {
  try {
    const raw = globalThis.localStorage.getItem(LOCALE_STORAGE_KEY);
    if (raw && (supportedLocales as readonly string[]).includes(raw)) {
      return raw as Locale;
    }
  } catch {
    return null;
  }
  return null;
}

export function writeStoredLocale(loc: Locale): void {
  try {
    globalThis.localStorage.setItem(LOCALE_STORAGE_KEY, loc);
  } catch {
    // ignore storage errors
  }
}
