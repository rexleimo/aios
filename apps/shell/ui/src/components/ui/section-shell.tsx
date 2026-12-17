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
        <p className="mb-2 font-rex-mono text-[11px] font-bold uppercase tracking-[.12em] text-rex-text underline decoration-[var(--rw-accent,#ffd43b)] decoration-[3px] underline-offset-4">{eyebrow}</p>
        <h1 className="font-rex-display text-[30px] leading-tight font-black tracking-tight text-rex-text">{title}</h1>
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
    <nav aria-label={ariaLabel} className="mb-6 flex flex-wrap gap-1 border-b-2 border-[var(--rw-strong,var(--color-rex-border))]">
      {items.map((item) => {
        const active = item.id === current;
        const className = `-mb-[2px] rounded-none border-b-4 px-3.5 py-2 text-xs transition-colors motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-rex-cyan ${active ? 'border-[var(--rw-selection-edge,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-bold text-[var(--rw-selection-ink,var(--color-rex-text))]' : 'border-transparent font-medium text-rex-text-muted hover:border-[var(--rw-grid,var(--color-rex-border))] hover:bg-[var(--rw-recessed,var(--color-rex-panel))] hover:text-rex-text'}`;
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
    <details className="border-t-2 border-[var(--rw-grid,var(--color-rex-border))] pt-3 text-xs leading-5 text-rex-text-muted">
      <summary className="cursor-pointer select-none font-medium hover:text-rex-text">{t('shell.details')}</summary>
      <div className="mt-3">{children}</div>
    </details>
  );
}
