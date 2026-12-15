'use client';
import { useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, PanelLeft } from 'lucide-react';
import { Badge, Button, Drawer, Sidebar, TextField, type SidebarGroup } from 'wild-ui';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

export function DocsShell({ locale, version, doc, allDocs, prevDoc, nextDoc }: { locale: Locale; version: string; doc: DocItem; allDocs: DocItem[]; prevDoc: DocItem | null; nextDoc: DocItem | null }) {
  const t = UI_STRINGS[locale];
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const [focus, setFocus] = useState(false);
  const activeHref = localeHref(locale, 'docs/' + doc.slug);
  const groups: SidebarGroup[] = useMemo(() => {
    const bySlug = new Map(allDocs.map(d => [d.slug, d]));
    return DOC_GROUPS.map(g => ({
      label: g.titles[locale],
      items: g.slugs.filter(s => { const d = bySlug.get(s); return d && (!query || d.title.toLowerCase().includes(query.toLowerCase())); }).map(s => ({ label: bySlug.get(s)!.title, href: localeHref(locale, 'docs/' + s) })),
    })).filter(g => g.items.length > 0);
  }, [allDocs, locale, query]);
  return (
    <div className="wild-container py-10">
      <div className={focus ? 'mx-auto max-w-[74ch]' : 'grid gap-8 items-start lg:grid-cols-[260px_minmax(0,1fr)] xl:grid-cols-[260px_minmax(0,1fr)_230px]'}>
        {!focus && <aside className="hidden lg:block sticky top-20 space-y-4"><TextField label={t.filterSidebar} value={query} onChange={e => setQuery(e.target.value)} /><Sidebar label={t.docs} groups={groups} activeHref={activeHref} /></aside>}
        <article className="wild-article min-w-0">
          <Button variant="outline" size="sm" className="lg:hidden mb-4" onClick={() => setOpen(true)}><PanelLeft /> {t.allDocs}</Button>
          <Drawer.Root open={open} onOpenChange={setOpen}><Drawer.Content><Drawer.Header><Drawer.Title>{t.allDocs}</Drawer.Title></Drawer.Header><Drawer.Body><Sidebar label={t.docs} groups={groups} activeHref={activeHref} /></Drawer.Body></Drawer.Content></Drawer.Root>
          <div className="flex items-center justify-between"><nav className="text-sm opacity-70"><a href={localeHref(locale)}>{t.home}</a> / <a href={localeHref(locale, 'docs')}>{t.docs}</a> / {doc.title}</nav><Badge tone="info">{`v${version}`}</Badge></div>
          <h1 className="wild-h1 mt-2 mb-5">{doc.title}</h1>
          <ReadingToolbar locale={locale} readMinutes={doc.readMinutes} focus={focus} onToggleFocus={() => setFocus(v => !v)} />
          <ProseContent html={doc.html} copyLabel={t.copy} copiedLabel={t.copied} />
          <nav className="mt-10 grid gap-4 border-t-2 border-[var(--rw-grid)] pt-6 sm:grid-cols-2">
            {prevDoc ? <a href={localeHref(locale, 'docs/' + prevDoc.slug)} className="block border-2 border-[var(--rw-outline)] bg-[var(--rw-surface)] p-4 rounded-[var(--rw-radius,4px)] hover:border-[var(--rw-strong)]"><ChevronLeft className="inline size-4" /> {prevDoc.title}</a> : <span />}
            {nextDoc ? <a href={localeHref(locale, 'docs/' + nextDoc.slug)} className="block text-right border-2 border-[var(--rw-outline)] bg-[var(--rw-surface)] p-4 rounded-[var(--rw-radius,4px)] hover:border-[var(--rw-strong)]">{nextDoc.title} <ChevronRight className="inline size-4" /></a> : <span />}
          </nav>
        </article>
        {!focus && <TocRail title={t.onThisPage} headings={doc.headings} />}
      </div>
    </div>
  );
}
