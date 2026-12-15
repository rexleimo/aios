'use client';

import { useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, PanelLeft } from 'lucide-react';
import { Badge, Button, Sidebar, TextField, type SidebarGroup } from 'wild-ui';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

export function DocsShell({ locale, version, doc, allDocs, prevDoc, nextDoc }: { locale: Locale; version: string; doc: DocItem; allDocs: DocItem[]; prevDoc: DocItem | null; nextDoc: DocItem | null }) {
  const [q, setQ] = useState('');
  const [open, setOpen] = useState(false);
  const [focus, setFocus] = useState(false);
  const t = UI_STRINGS[locale];
  const activeHref = localeHref(locale, 'docs/' + doc.slug);

  const groups: SidebarGroup[] = useMemo(() => {
    const bySlug = new Map(allDocs.map(d => [d.slug, d]));
    return DOC_GROUPS.map(g => ({
      label: g.titles[locale],
      items: g.slugs
        .map(s => bySlug.get(s))
        .filter((d): d is DocItem => Boolean(d) && d!.slug !== 'index' && d!.title.toLowerCase().includes(q.toLowerCase()))
        .map(d => ({ href: localeHref(locale, 'docs/' + d.slug), label: d.title })),
    })).filter(g => g.items.length > 0);
  }, [q, allDocs, locale]);

  return (
    <div className={focus ? 'max-w-3xl mx-auto' : ''}>
      <Button variant="ghost" size="icon" onClick={() => setOpen(true)} aria-label={t.menu} className="lg:hidden">
        <PanelLeft />
      </Button>

      {open && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="fixed inset-0 bg-black/50" onClick={() => setOpen(false)} />
          <div className="fixed inset-y-0 left-0 w-72 bg-background shadow-lg overflow-y-auto">
            <Sidebar label={t.menu} groups={groups} activeHref={activeHref} />
          </div>
        </div>
      )}

      <aside className="hidden lg:block">
        <TextField label={t.search} value={q} onChange={(e: React.ChangeEvent<HTMLInputElement>) => setQ(e.target.value)} placeholder={t.search} />
        <Sidebar label={t.menu} groups={groups} activeHref={activeHref} />
      </aside>

      <main>
        <ReadingToolbar locale={locale} readMinutes={doc.readMinutes} focus={focus} onToggleFocus={() => setFocus((v) => !v)} />
        <ProseContent html={doc.html} copyLabel={t.copy} copiedLabel={t.copied} />

        {!focus && <TocRail title={t.onThisPage} headings={doc.headings} />}

        <nav className="flex justify-between">
          {prevDoc ? (
            <a href={localeHref(locale, 'docs/' + prevDoc.slug)}>
              <ChevronLeft /> {prevDoc.title}
            </a>
          ) : <span />}
          {nextDoc ? (
            <a href={localeHref(locale, 'docs/' + nextDoc.slug)}>
              {nextDoc.title} <ChevronRight />
            </a>
          ) : <span />}
        </nav>
      </main>
    </div>
  );
}
