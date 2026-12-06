import { createI18n } from 'vue-i18n';

import {
  defaultLocale,
  messages,
  readStoredLocale,
  type Locale,
  type MessageSchema,
} from '@/shared/i18n';

export const i18n = createI18n<[MessageSchema], Locale>({
  locale: readStoredLocale() ?? defaultLocale,
  fallbackLocale: defaultLocale,
  messages,
});
