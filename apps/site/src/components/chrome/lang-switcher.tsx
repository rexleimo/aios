'use client';

import { Globe, ChevronDown } from 'lucide-react';
import { useCallback, useEffect, useRef, useState } from 'react';
import { LANG_NAMES, LOCALES, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

interface LangSwitcherProps {
  locale: Locale;
  suffix: string;
  availableLocales?: readonly Locale[];
}

export function LangSwitcher({
  locale,
  suffix,
  availableLocales = LOCALES,
}: LangSwitcherProps) {
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const buttonRef = useRef<HTMLButtonElement>(null);

  const close = useCallback(() => {
    setOpen(false);
    buttonRef.current?.focus();
  }, []);

  useEffect(() => {
    if (!open) return;

    function handleClickOutside(e: MouseEvent) {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    }

    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === 'Escape') close();
    }

    document.addEventListener('mousedown', handleClickOutside);
    document.addEventListener('keydown', handleKeyDown);
    return () => {
      document.removeEventListener('mousedown', handleClickOutside);
      document.removeEventListener('keydown', handleKeyDown);
    };
  }, [open, close]);

  return (
    <div ref={containerRef} className="relative inline-block">
      <button
        ref={buttonRef}
        type="button"
        aria-haspopup="true"
        aria-expanded={open}
        aria-label={LANG_NAMES[locale]}
        onClick={() => setOpen((prev) => !prev)}
        className="h-8 inline-flex items-center gap-1.5 rounded-rex-sm border border-rex-border bg-rex-panel px-2.5 text-xs font-medium text-rex-text-muted hover:text-rex-text transition-colors cursor-pointer"
      >
        <Globe className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
        <span>{LANG_NAMES[locale]}</span>
        <ChevronDown
          className={`h-3.5 w-3.5 shrink-0 transition-transform ${open ? 'rotate-180' : ''}`}
          aria-hidden="true"
        />
      </button>

      {open && (
        <ul
          role="menu"
          className="absolute right-0 z-50 mt-1.5 min-w-[9.5rem] overflow-hidden rounded-rex-md border border-rex-border bg-rex-bg-elevated py-1 shadow-lg"
        >
          {availableLocales.map((loc) => (
            <li key={loc} role="none">
              <a
                role="menuitem"
                href={localeHref(loc, suffix)}
                hrefLang={loc}
                lang={loc}
                aria-current={loc === locale ? 'page' : undefined}
                onClick={() => setOpen(false)}
                className={`block px-3 py-2 text-xs transition-colors hover:bg-rex-panel-soft ${
                  loc === locale ? 'font-semibold text-rex-blue bg-rex-panel' : 'text-rex-text'
                }`}
              >
                {LANG_NAMES[loc]}
              </a>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
