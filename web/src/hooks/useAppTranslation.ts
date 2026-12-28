import { useI18n } from '@/contexts/I18nContext';

export function useAppTranslation() {
  const { t, i18n, language } = useI18n();
  return { t, i18n, language };
}
