'use client';

import { Badge } from 'wild-ui';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

export function SiteFooter({ locale, version }: { locale: Locale; version: string }) {
  const t = UI_STRINGS[locale];
  return (
    <footer className="mt-16 border-t-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="wild-container flex flex-col items-center justify-between gap-4 py-10 sm:flex-row">
        <div className="flex items-center gap-3">
          <img src="/mark.png" alt="" width={28} height={28} />
          <Badge tone="info">v{version} · {t.localFirstBadge}</Badge>
        </div>
        <nav className="flex flex-wrap items-center gap-x-6 gap-y-2 text-sm">
          <a href={localeHref(locale, '/')} className="hover:text-[var(--rw-accent)]">{t.home}</a>
          <a href={localeHref(locale, '/docs')} className="hover:text-[var(--rw-accent)]">{t.docs}</a>
          <a href={localeHref(locale, '/blog')} className="hover:text-[var(--rw-accent)]">{t.blog}</a>
          <a href="https://github.com/rexleimo/aios/releases" className="hover:text-[var(--rw-accent)]">{t.releases}</a>
          <a href="/llms.txt" className="hover:text-[var(--rw-accent)]">llms.txt</a>
          <a href="/sitemap.xml" className="hover:text-[var(--rw-accent)]">sitemap.xml</a>
        </nav>
        <p className="wild-meta">MIT License · RexAI Team</p>
      </div>
    </footer>
  );
}
