import ru from './ru.json';
import tk from './tk.json';

export const messages = { ru, tk } as const;
export type MessageSchema = typeof ru;
export const defaultLocale = 'ru';
export const supportedLocales = ['ru', 'tk'] as const;
export type Locale = (typeof supportedLocales)[number];
