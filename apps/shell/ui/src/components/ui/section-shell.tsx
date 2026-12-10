'use client';

import type { ReactNode } from 'react';
import { t } from '../../i18n/t.mjs';

export type SectionNavItem = {
  id: string;
  label: string;
  href: string;
};

export function SectionHeader({
  eyebrow,
  title,
  description,
  action,
}: {
  eyebrow: string;
  title: string;
  description: string;
  action?: ReactNode;
}) {
  return (
    <header className="mb-5 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        <p className="mb-2 text-[11px] font-medium tracking-[.1em] text-rex-text-muted">{eyebrow}</p>
        <h1 className="font-rex-display text-[30px] leading-tight font-semibold tracking-tight text-rex-text">{title}</h1>
        <p className="mt-2 max-w-3xl truncate text-sm leading-6 text-rex-text-muted">{description}</p>
      </div>
      {action}
    </header>
  );
}

export function SubNav({
  ariaLabel,
  items,
  current,
  onNavigate,
}: {
  ariaLabel: string;
  items: readonly SectionNavItem[];
  current: string;
  onNavigate?: (id: string) => void;
}) {
  return (
    <nav aria-label={ariaLabel} className="mb-6 flex flex-wrap gap-1 border-b border-rex-border">
      {items.map((item) => {
        const active = item.id === current;
        const className = `-mb-px rounded-t-lg border-b-2 px-3 py-2 text-xs font-medium transition-colors motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-rex-cyan ${active ? 'border-rex-cyan text-rex-text' : 'border-transparent text-rex-text-muted hover:border-rex-border hover:text-rex-text'}`;
        return onNavigate ? (
          <button key={item.id} type="button" className={className} aria-current={active ? 'page' : undefined} onClick={() => onNavigate(item.id)}>
            {item.label}
          </button>
        ) : (
          <a key={item.id} className={className} href={item.href} aria-current={active ? 'page' : undefined}>
            {item.label}
          </a>
        );
      })}
    </nav>
  );
}

/** One closed-by-default home for page-level explanations and diagnostics. */
export function SectionDetails({ children }: { children: ReactNode }) {
  return (
    <details className="border-t border-rex-border pt-3 text-xs leading-5 text-rex-text-muted">
      <summary className="cursor-pointer select-none font-medium hover:text-rex-text">{t('shell.details')}</summary>
      <div className="mt-3">{children}</div>
    </details>
  );
}
