'use client';

import { Select } from '../components/ui/primitives';
import { useLocale, useT } from './provider';

const LABELS: Record<string, string> = Object.freeze({
  'zh-CN': '简体中文',
  en: 'English',
  ja: '日本語',
});

export function LocaleSwitcher() {
  const { locale, setLocale, locales } = useLocale();
  const t = useT();
  return (
    <div className="shrink-0">
      <span className="sr-only">{t('shell.language')}</span>
      <Select
        size="sm"
        aria-label={t('shell.language')}
        value={locale}
        onValueChange={setLocale}
        className="w-auto min-w-[104px]"
        options={locales.map((item) => ({ value: item, label: LABELS[item] ?? item }))}
      />
    </div>
  );
}
