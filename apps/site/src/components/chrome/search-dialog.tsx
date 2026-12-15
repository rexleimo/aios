'use client';

import { useCallback, useEffect, useRef, useState } from 'react';
import { Search, X, FileText, BookOpen } from 'lucide-react';
import type { Locale, SearchEntry } from '../../lib/site-types';

interface SearchDialogProps {
  locale: Locale;
  label: string;
  placeholder: string;
  emptyLabel: string;
}

export function SearchDialog({ locale, label, placeholder, emptyLabel }: SearchDialogProps) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [entries, setEntries] = useState<SearchEntry[]>([]);
  const [fetched, setFetched] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!open || fetched) return;
    fetch(`/search-index-${locale}.json`)
      .then((r) => (r.ok ? r.json() : []))
      .then((data: SearchEntry[]) => {
        setEntries(Array.isArray(data) ? data : []);
        setFetched(true);
      })
      .catch(() => setFetched(true));
  }, [open, fetched, locale]);

  useEffect(() => {
    const handler = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
        e.preventDefault();
        setOpen((prev) => !prev);
      } else if (e.key === 'Escape') {
        setOpen(false);
      }
    };
    window.addEventListener('keydown', handler);
    return () => window.removeEventListener('keydown', handler);
  }, []);

  useEffect(() => {
    if (open) {
      setQuery('');
      requestAnimationFrame(() => inputRef.current?.focus());
    }
  }, [open]);

  const trimmed = query.trim().toLowerCase();
  const results = trimmed
    ? entries
        .filter(
          (item) =>
            item.title.toLowerCase().includes(trimmed) ||
            item.description.toLowerCase().includes(trimmed) ||
            item.snippet.toLowerCase().includes(trimmed),
        )
        .slice(0, 12)
    : [];

  const handleBackdrop = useCallback((e: React.MouseEvent) => {
    if (e.target === e.currentTarget) setOpen(false);
  }, []);

  return (
    <>
      <button
        type="button"
        onClick={() => setOpen(true)}
        aria-label={label}
        className="h-8 inline-flex items-center gap-2 rounded-rex-sm border border-rex-border bg-rex-panel px-2.5 text-xs text-rex-text-muted hover:text-rex-text transition-colors cursor-pointer"
      >
        <Search className="h-3.5 w-3.5" aria-hidden="true" />
        <span className="hidden sm:inline">{label}</span>
        <kbd className="hidden rounded border border-rex-border bg-rex-bg-elevated px-1.5 py-0.5 text-[10px] font-rex-mono leading-none md:inline-block">
          Ctrl+K
        </kbd>
      </button>

      {open && (
        <div
          className="fixed inset-0 z-50 flex items-start justify-center bg-black/50 backdrop-blur-xs pt-[12vh] px-4"
          onClick={handleBackdrop}
        >
          <div className="w-full max-w-xl overflow-hidden rounded-rex-lg border border-rex-border bg-rex-bg-elevated shadow-2xl">
            <div className="flex items-center gap-2.5 border-b border-rex-border px-4 py-3">
              <Search className="h-4 w-4 shrink-0 text-rex-text-muted" aria-hidden="true" />
              <input
                ref={inputRef}
                type="search"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder={placeholder}
                className="flex-1 bg-transparent text-sm text-rex-text outline-none placeholder:text-rex-text-soft"
              />
              <button
                type="button"
                onClick={() => setOpen(false)}
                aria-label="Close"
                className="rounded p-1 text-rex-text-muted hover:text-rex-text cursor-pointer"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="max-h-[60vh] overflow-y-auto p-2">
              {trimmed && results.length === 0 && (
                <p className="py-8 text-center text-sm text-rex-text-muted">{emptyLabel}</p>
              )}
              {!trimmed && (
                <p className="py-8 text-center text-sm text-rex-text-muted">{placeholder}</p>
              )}
              {results.map((item) => (
                <a
                  key={`${item.kind}:${item.slug}`}
                  href={item.url}
                  onClick={() => setOpen(false)}
                  className="flex items-start gap-3 rounded-rex-sm px-3 py-2.5 hover:bg-rex-panel transition-colors"
                >
                  {item.kind === 'blog' ? (
                    <BookOpen className="h-4 w-4 mt-0.5 shrink-0 text-rex-violet" aria-hidden="true" />
                  ) : (
                    <FileText className="h-4 w-4 mt-0.5 shrink-0 text-rex-blue" aria-hidden="true" />
                  )}
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-sm font-medium text-rex-text">{item.title}</span>
                      <span className="shrink-0 rounded bg-rex-panel-soft px-1.5 py-0.5 text-[10px] uppercase text-rex-text-muted">
                        {item.kind}
                      </span>
                    </div>
                    {(item.description || item.snippet) && (
                      <p className="mt-0.5 line-clamp-2 text-xs text-rex-text-muted">
                        {item.description || item.snippet}
                      </p>
                    )}
                  </div>
                </a>
              ))}
            </div>
          </div>
        </div>
      )}
    </>
  );
}
