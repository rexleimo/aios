'use client';

import { Badge } from 'wild-ui';
import { AIOS_PRO_URL, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';
import { AiosLogo } from './aios-logo';

export function SiteFooter({ locale, version }: { locale: Locale; version: string }) {
  const t = UI_STRINGS[locale];
  return (
    <footer className="mt-20 border-t-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="wild-container flex flex-col items-center justify-between gap-6 py-10 sm:flex-row">
        <div className="flex items-center gap-3">
          <AiosLogo size={24} />
          <Badge tone="neutral">v{version} · {t.localFirstBadge}</Badge>
        </div>
        <nav aria-label="Footer" className="flex flex-wrap items-center justify-center gap-x-5 gap-y-2.5 text-sm">
          <a href={localeHref(locale, '/')} className="px-2 py-1 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.home}</a>
          <a href={localeHref(locale, '/docs')} className="px-2 py-1 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.docs}</a>
          <a href={localeHref(locale, '/blog')} className="px-2 py-1 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.blog}</a>
          <a href={localeHref(locale, '/pro')} className="px-2 py-1 font-semibold hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.pro}</a>
          <a href={AIOS_PRO_URL} target="_blank" rel="noreferrer" className="px-2 py-1 font-mono text-xs hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">aios-pro.rexai.top</a>
          <a href="https://github.com/rexleimo/aios/releases" target="_blank" rel="noreferrer" className="px-2 py-1 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.releases}</a>
          <a href="/llms.txt" className="px-2 py-1 font-mono text-xs hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">llms.txt</a>
          <a href="/sitemap.xml" className="px-2 py-1 font-mono text-xs hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">sitemap.xml</a>
        </nav>
        <p className="wild-meta">MIT License · RexAI Team</p>
      </div>
    </footer>
  );
}
