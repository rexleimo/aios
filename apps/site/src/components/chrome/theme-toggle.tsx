'use client';

import { useCallback, useEffect, useState } from 'react';
import { Monitor, Sun, Moon } from 'lucide-react';

type ThemeMode = 'system' | 'light' | 'dark';

const STORAGE_KEY = 'rex-theme';
const ORDER: ThemeMode[] = ['system', 'light', 'dark'];

function resolveTheme(mode: ThemeMode): 'light' | 'dark' {
  if (mode === 'system') {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }
  return mode;
}

function applyTheme(mode: ThemeMode) {
  const resolved = resolveTheme(mode);
  document.documentElement.setAttribute('data-rex-theme', resolved);
}

export function ThemeToggle({
  labels,
}: {
  labels: { system: string; light: string; dark: string };
}) {
  const [mode, setMode] = useState<ThemeMode>('system');

  useEffect(() => {
    const stored = localStorage.getItem(STORAGE_KEY) as ThemeMode | null;
    const initial = stored && ORDER.includes(stored) ? stored : 'system';
    setMode(initial);
    applyTheme(initial);
  }, []);

  useEffect(() => {
    if (mode !== 'system') return;
    const mql = window.matchMedia('(prefers-color-scheme: dark)');
    const handler = () => applyTheme('system');
    mql.addEventListener('change', handler);
    return () => mql.removeEventListener('change', handler);
  }, [mode]);

  const cycle = useCallback(() => {
    setMode((prev) => {
      const next = ORDER[(ORDER.indexOf(prev) + 1) % ORDER.length];
      localStorage.setItem(STORAGE_KEY, next);
      applyTheme(next);
      return next;
    });
  }, []);

  const label = labels[mode];

  return (
    <button
      type="button"
      onClick={cycle}
      aria-label={label}
      title={label}
      className="h-8 px-2.5 rounded-rex-sm border border-rex-border bg-rex-panel text-rex-text-muted hover:text-rex-text inline-flex items-center gap-1.5 text-xs font-medium transition-colors cursor-pointer"
    >
      {mode === 'system' && <Monitor size={15} aria-hidden="true" />}
      {mode === 'light' && <Sun size={15} aria-hidden="true" />}
      {mode === 'dark' && <Moon size={15} aria-hidden="true" />}
      <span className="hidden md:inline">{label}</span>
    </button>
  );
}
