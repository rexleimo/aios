'use client';

import { useState } from 'react';
import { Menu, X, Github } from 'lucide-react';
import { ThemeToggle } from './theme-toggle';
import { LangSwitcher } from './lang-switcher';
import { SearchDialog } from './search-dialog';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

interface SiteHeaderProps {
  locale: Locale;
  version: string;
  suffix?: string;
  availableLocales?: readonly Locale[];
}

export function SiteHeader({
  locale,
  version,
  suffix = '',
  availableLocales,
}: SiteHeaderProps) {
  const [mobileOpen, setMobileOpen] = useState(false);
  const t = UI_STRINGS[locale];

  const navLinks = [
    { label: t.home, href: localeHref(locale), external: false },
    { label: t.docs, href: localeHref(locale, 'docs'), external: false },
    { label: t.blog, href: localeHref(locale, 'blog'), external: false },
    { label: t.releases, href: 'https://github.com/rexleimo/aios/releases', external: true },
  ];

  return (
    <header className="sticky top-0 z-40 w-full border-b border-rex-border bg-rex-bg/85 backdrop-blur-md">
      <div className="mx-auto flex h-16 max-w-7xl items-center justify-between gap-4 px-4 sm:px-6 lg:px-8">
        <div className="flex items-center gap-6">
          <a href={localeHref(locale)} className="flex shrink-0 items-center gap-2.5">
            <img
              src="/assets/media/aios/mark.png"
              alt="AIOS"
              width={28}
              height={28}
              className="h-7 w-7 rounded-md"
            />
            <span className="font-rex-display text-base font-bold tracking-tight text-rex-text">
              AIOS
            </span>
            <span className="rounded-full border border-rex-border bg-rex-panel px-2 py-0.5 text-[11px] font-rex-mono font-medium text-rex-blue">
              v{version}
            </span>
          </a>

          <nav className="hidden items-center gap-5 md:flex" aria-label="Main navigation">
            {navLinks.map((link) => (
              <a
                key={link.label}
                href={link.href}
                {...(link.external ? { target: '_blank', rel: 'noopener noreferrer' } : {})}
                className="text-sm font-medium text-rex-text-muted transition-colors hover:text-rex-text"
              >
                {link.label}
              </a>
            ))}
          </nav>
        </div>

        <div className="flex items-center gap-2">
          <SearchDialog
            locale={locale}
            label={t.searchDocs}
            placeholder={t.searchPlaceholder}
            emptyLabel={t.noMatch}
          />
          <LangSwitcher locale={locale} suffix={suffix} availableLocales={availableLocales} />
          <ThemeToggle
            labels={{
              system: t.themeSystem,
              light: t.themeLight,
              dark: t.themeDark,
            }}
          />
          <a
            href="https://github.com/rexleimo/aios"
            target="_blank"
            rel="noopener noreferrer"
            className="hidden h-8 w-8 items-center justify-center rounded-rex-sm border border-rex-border bg-rex-panel text-rex-text-muted transition-colors hover:text-rex-text sm:inline-flex"
            aria-label="AIOS on GitHub"
          >
            <Github className="h-4 w-4" />
          </a>

          <button
            type="button"
            onClick={() => setMobileOpen((prev) => !prev)}
            className="inline-flex h-8 w-8 items-center justify-center rounded-rex-sm border border-rex-border bg-rex-panel text-rex-text-muted hover:text-rex-text md:hidden cursor-pointer"
            aria-expanded={mobileOpen}
            aria-label="Toggle menu"
          >
            {mobileOpen ? <X className="h-4 w-4" /> : <Menu className="h-4 w-4" />}
          </button>
        </div>
      </div>

      {mobileOpen && (
        <nav className="border-t border-rex-border bg-rex-panel px-4 py-3 md:hidden" aria-label="Mobile navigation">
          <ul className="space-y-1">
            {navLinks.map((link) => (
              <li key={link.label}>
                <a
                  href={link.href}
                  {...(link.external ? { target: '_blank', rel: 'noopener noreferrer' } : {})}
                  onClick={() => setMobileOpen(false)}
                  className="block rounded-rex-sm px-3 py-2 text-sm font-medium text-rex-text-muted hover:bg-rex-panel-soft hover:text-rex-text"
                >
                  {link.label}
                </a>
              </li>
            ))}
            <li className="border-t border-rex-border pt-2">
              <a
                href="https://github.com/rexleimo/aios"
                target="_blank"
                rel="noopener noreferrer"
                onClick={() => setMobileOpen(false)}
                className="flex items-center gap-2 rounded-rex-sm px-3 py-2 text-sm font-medium text-rex-text-muted hover:bg-rex-panel-soft hover:text-rex-text"
              >
                <Github className="h-4 w-4" />
                <span>GitHub</span>
              </a>
            </li>
          </ul>
        </nav>
      )}
    </header>
  );
}
