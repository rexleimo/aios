'use client';

import { Folder, LockKeyhole } from 'lucide-react';

export function ProjectButton({
  name,
  description,
  active,
  locked,
  onClick,
}: {
  name: string;
  description?: string;
  active: boolean;
  locked?: boolean;
  onClick: () => void;
}) {
  return (
    <button
      onClick={onClick}
      aria-label={description ? `${name} · ${description}` : name}
      aria-pressed={active}
      className={`flex items-center gap-2 rounded-none border-2 px-2.5 py-2.5 text-left text-xs focus-visible:outline-2 focus-visible:outline-rex-cyan ${active ? 'border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-semibold text-[var(--rw-selection-ink,var(--color-rex-text))]' : 'border-transparent text-rex-text-muted hover:border-[var(--rw-grid,var(--color-rex-border))] hover:bg-[var(--rw-recessed,var(--color-rex-panel))] hover:text-rex-text'}`}
    >
      <Folder size={14} className="shrink-0" />
      <span className="min-w-0">
        <span className="block truncate">{name}</span>
        {description && (
          <span className="mt-1 block truncate text-[10px] text-rex-text-muted" title={description}>
            {description}
          </span>
        )}
      </span>
      {locked && <LockKeyhole size={11} className="ml-auto shrink-0" />}
    </button>
  );
}
