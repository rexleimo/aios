'use client';

import { useEffect, useMemo, useState } from 'react';
import { Command } from 'wild-ui';
import { UI_STRINGS } from '../../lib/site-config';
import type { Locale, SearchEntry } from '../../lib/site-types';

interface CommandItem {
  id: string;
  label: string;
  description: string;
  keywords: string[];
}

export function SearchDialog({ locale }: { locale: Locale }) {
  const [entries, setEntries] = useState<SearchEntry[]>([]);
  const t = UI_STRINGS[locale];

  useEffect(() => {
    let cancelled = false;
    fetch(`/search-index-${locale}.json`)
      .then((res) => (res.ok ? res.json() : []))
      .then((data: SearchEntry[]) => {
        if (!cancelled) setEntries(data);
      })
      .catch(() => {
        if (!cancelled) setEntries([]);
      });
    return () => {
      cancelled = true;
    };
  }, [locale]);

  const items = useMemo<CommandItem[]>(
    () =>
      entries.map((entry) => ({
        id: entry.url,
        label: entry.title,
        description: `${entry.kind.toUpperCase()} · ${entry.description || entry.snippet}`.slice(0, 110),
        keywords: [entry.slug, entry.kind, entry.snippet],
      })),
    [entries]
  );

  return (
    <Command
      label={t.searchDocs}
      triggerLabel={t.searchDocs}
      searchLabel={t.searchPlaceholder}
      emptyLabel={t.noMatch}
      items={items}
      shortcut={true}
      onSelect={(item) => {
        window.location.href = item.id;
      }}
    />
  );
}
