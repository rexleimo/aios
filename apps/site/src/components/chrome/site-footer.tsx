'use client';

import { Badge } from 'wild-ui';
import { AIOS_PRO_URL, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

export function SiteFooter({ locale, version }: { locale: Locale; version: string }) {
  const t = UI_STRINGS[locale];
  return (
    <footer className="mt-16 border-t-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="wild-container flex flex-col items-center justify-between gap-4 py-10 sm:flex-row">
        <div className="flex items-center gap-3">
          <img src="/assets/media/aios/mark.png" alt="AIOS" width={28} height={28} className="border border-[var(--rw-strong)]" />
          <Badge tone="info">v{version} · {t.localFirstBadge}</Badge>
        </div>
        <nav className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
          <a href={localeHref(locale, '/')} className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.home}</a>
          <a href={localeHref(locale, '/docs')} className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.docs}</a>
          <a href={localeHref(locale, '/blog')} className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.blog}</a>
          <a href={localeHref(locale, '/pro')} className="px-1.5 py-0.5 font-semibold hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.pro}</a>
          <a href={AIOS_PRO_URL} target="_blank" rel="noreferrer" className="px-1.5 py-0.5 font-mono text-xs hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">aios-pro.rexai.top</a>
          <a href="https://github.com/rexleimo/aios/releases" className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">{t.releases}</a>
          <a href="/llms.txt" className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">llms.txt</a>
          <a href="/sitemap.xml" className="px-1.5 py-0.5 hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]">sitemap.xml</a>
        </nav>
        <p className="wild-meta">MIT License · RexAI Team</p>
      </div>
    </footer>
  );
}
