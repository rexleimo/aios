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
  const [q, setQ] = useState('');
  const [open, setOpen] = useState(false);
  const [focus, setFocus] = useState(false);
  const activeHref = localeHref(locale, 'docs/' + doc.slug);
  const groups: SidebarGroup[] = useMemo(() => {
    const bySlug = new Map(allDocs.map((d) => [d.slug, d]));
    return DOC_GROUPS.map((g) => ({ label: g.titles[locale], items: g.slugs.filter((s) => { const item = bySlug.get(s); return item && (!q || item.title.toLowerCase().includes(q.toLowerCase())); }).map((s) => ({ label: bySlug.get(s)!.title, href: localeHref(locale, 'docs/' + s) })) })).filter((g) => g.items.length > 0);
  }, [allDocs, locale, q]);
  return (
    <div className="wild-container py-10">
      <div className={focus ? 'mx-auto max-w-3xl' : 'grid gap-8 items-start lg:grid-cols-[260px_minmax(0,1fr)] xl:grid-cols-[260px_minmax(0,1fr)_220px]'}>
        {!focus && <aside className="hidden lg:block sticky top-20 space-y-4"><TextField label={t.filterSidebar} value={q} onChange={(e) => setQ(e.target.value)} placeholder={t.filterSidebar} /><Sidebar label={t.docs} groups={groups} activeHref={activeHref} /></aside>}
        <article className="wild-article min-w-0">
          <Button variant="outline" size="sm" className="lg:hidden mb-4" onClick={() => setOpen(true)}><PanelLeft className="h-4 w-4" />{t.allDocs}</Button>
          <Drawer.Root open={open} onOpenChange={setOpen}><Drawer.Content><Drawer.Header><Drawer.Title>{t.allDocs}</Drawer.Title></Drawer.Header><Drawer.Body><Sidebar label={t.docs} groups={groups} activeHref={activeHref} /></Drawer.Body></Drawer.Content></Drawer.Root>
          <nav className="wild-meta mb-2"><a href={localeHref(locale)}>{t.home}</a> / <a href={localeHref(locale, 'docs')}>{t.docs}</a> / {doc.title}</nav>
          <Badge tone="info">v{version}</Badge>
          <h1 className="wild-h1 mt-3 mb-3">{doc.title}</h1>
          <ReadingToolbar locale={locale} readMinutes={doc.readMinutes} focus={focus} onToggleFocus={() => setFocus((v) => !v)} />
          <ProseContent html={doc.html} copyLabel={t.copy} copiedLabel={t.copied} />
          <nav className="flex justify-between mt-8">
            {prevDoc ? <a href={localeHref(locale, 'docs/' + prevDoc.slug)} className="wild-link"><ChevronLeft className="h-4 w-4" />{prevDoc.title}</a> : <span />}
            {nextDoc ? <a href={localeHref(locale, 'docs/' + nextDoc.slug)} className="wild-link">{nextDoc.title}<ChevronRight className="h-4 w-4" /></a> : <span />}
          </nav>
        </article>
        {!focus && <TocRail title={t.onThisPage} headings={doc.headings} />}
      </div>
    </div>
  );
}
