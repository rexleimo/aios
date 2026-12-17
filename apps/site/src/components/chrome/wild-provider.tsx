'use client';

import { createContext, useContext, useEffect, useState, type ReactNode } from 'react';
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
  const [scheme, setScheme] = useState<ColorScheme>('light');
  const [wildness, setWildnessState] = useState<Wildness>('wild');

  useEffect(() => {
    const el = document.documentElement;
    const theme = el.dataset.rwTheme;
    if (theme === 'dark' || theme === 'light') {
      setScheme(theme);
    }
    const w = el.dataset.rwWildness;
    if (w === 'wild' || w === 'standard' || w === 'restrained') {
      setWildnessState(w);
    }
  }, []);

  const toggleScheme = () => {
    const next: ColorScheme = scheme === 'light' ? 'dark' : 'light';
    localStorage.setItem('wild-theme', next);
    document.documentElement.dataset.rwTheme = next;
    setScheme(next);
  };

  const setWildness = (w: Wildness) => {
    localStorage.setItem('wild-wildness', w);
    document.documentElement.dataset.rwWildness = w;
    setWildnessState(w);
  };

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
