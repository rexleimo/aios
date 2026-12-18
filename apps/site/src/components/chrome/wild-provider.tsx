'use client';

import { createContext, useContext, useEffect, type ReactNode } from 'react';
import { LocaleProvider, Theme, type ColorScheme, type Wildness } from 'wild-ui';
import type { Locale } from '../../lib/site-types';

interface WildContextValue {
  scheme: ColorScheme;
  wildness: Wildness;
  toggleScheme: () => void;
  setWildness: (w: Wildness) => void;
}

const WildContext = createContext<WildContextValue | null>(null);

export function useWildSite(): WildContextValue {
  const ctx = useContext(WildContext);
  if (!ctx) throw new Error('useWildSite must be used within WildSiteProvider');
  return ctx;
}

interface WildSiteProviderProps {
  locale: Locale;
  children: ReactNode;
}

export function WildSiteProvider({ locale, children }: WildSiteProviderProps) {
  const scheme: ColorScheme = 'light';
  const wildness: Wildness = 'wild';
  const toggleScheme = () => {};
  const setWildness = () => {};

  useEffect(() => {
    const el = document.documentElement;
    el.dataset.rwTheme = 'light';
    el.dataset.rwWildness = 'wild';
    el.dataset.rwRecipe = 'product';
  }, []);

  return (
    <WildContext.Provider value={{ scheme, wildness, toggleScheme, setWildness }}>
      <LocaleProvider locale={locale === 'zh' ? 'zh-CN' : 'en-US'}>
        <Theme scheme={scheme} wildness={wildness} recipe="product" lang={locale} className="min-h-screen">
          {children}
        </Theme>
      </LocaleProvider>
    </WildContext.Provider>
  );
}
