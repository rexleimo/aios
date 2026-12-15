import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

interface SiteFooterProps {
  locale: Locale;
  version: string;
}

export function SiteFooter({ locale, version }: SiteFooterProps) {
  const t = UI_STRINGS[locale];

  return (
    <footer className="mt-16 border-t border-rex-border bg-rex-panel">
      <div className="mx-auto max-w-7xl px-4 py-10 sm:px-6 lg:px-8">
        <div className="flex flex-col gap-8 md:flex-row md:items-center md:justify-between">
          <div className="flex items-center gap-3">
            <a href={localeHref(locale)} className="flex items-center gap-2.5">
              <img
                src="/assets/media/aios/mark.png"
                alt="AIOS"
                width={26}
                height={26}
                className="h-6 w-6 rounded-md"
              />
              <span className="font-rex-display text-sm font-bold text-rex-text">AIOS</span>
            </a>
            <span className="rounded-full border border-rex-border bg-rex-bg-elevated px-2.5 py-0.5 text-[11px] font-rex-mono text-rex-text-muted">
              v{version} · {t.localFirstBadge}
            </span>
          </div>

          <nav className="flex flex-wrap items-center gap-x-6 gap-y-2 text-xs text-rex-text-muted">
            <a href={localeHref(locale)} className="hover:text-rex-text transition-colors">
              {t.home}
            </a>
            <a href={localeHref(locale, 'docs')} className="hover:text-rex-text transition-colors">
              {t.docs}
            </a>
            <a href={localeHref(locale, 'blog')} className="hover:text-rex-text transition-colors">
              {t.blog}
            </a>
            <a href="/llms.txt" className="hover:text-rex-text transition-colors">
              {t.llmsTxt}
            </a>
            <a href="/sitemap.xml" className="hover:text-rex-text transition-colors">
              {t.sitemap}
            </a>
            <a
              href="https://github.com/rexleimo/aios"
              target="_blank"
              rel="noopener noreferrer"
              className="hover:text-rex-text transition-colors"
            >
              GitHub (MIT)
            </a>
          </nav>
        </div>
      </div>
    </footer>
  );
}
