'use client';
import { useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, PanelLeft } from 'lucide-react';
import { Badge, Button, Drawer, Sidebar, TextField, type SidebarGroup } from 'wild-ui';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

export function DocsShell({
  locale,
  version,
  doc,
  allDocs,
  prevDoc,
  nextDoc,
}: {
  locale: Locale;
  version: string;
  doc: DocItem;
  allDocs: DocItem[];
  prevDoc: DocItem | null;
  nextDoc: DocItem | null;
}) {
  const t = UI_STRINGS[locale];
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const [focus, setFocus] = useState(false);
  const activeHref = localeHref(locale, 'docs/' + doc.slug);

  const groups: SidebarGroup[] = useMemo(() => {
    const bySlug = new Map(allDocs.map((d) => [d.slug, d]));
    return DOC_GROUPS.map((g) => ({
      label: g.titles[locale],
      items: g.slugs
        .filter((s) => {
          const d = bySlug.get(s);
          return d && (!query || d.title.toLowerCase().includes(query.toLowerCase()));
        })
        .map((s) => ({ label: bySlug.get(s)!.title, href: localeHref(locale, 'docs/' + s) })),
    })).filter((g) => g.items.length > 0);
  }, [allDocs, locale, query]);

  return (
    <div className="wild-container py-12">
      <div
        className={
          focus
            ? 'mx-auto max-w-[74ch]'
            : 'grid gap-8 items-start lg:grid-cols-[260px_minmax(0,1fr)] xl:grid-cols-[260px_minmax(0,1fr)_240px]'
        }
      >
        {!focus && (
          <aside className="hidden lg:block sticky top-24 max-h-[calc(100vh-7rem)] space-y-4 overflow-y-auto pr-1">
            <TextField
              label={t.filterSidebar}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            <Sidebar label={t.docs} groups={groups} activeHref={activeHref} />
          </aside>
        )}

        <article className="wild-article min-w-0">
          <Button
            variant="outline"
            size="sm"
            className="lg:hidden mb-5"
            onClick={() => setOpen(true)}
          >
            <PanelLeft className="h-4 w-4" /> {t.allDocs}
          </Button>
          <Drawer.Root open={open} onOpenChange={setOpen}>
            <Drawer.Content>
              <Drawer.Header>
                <Drawer.Title>{t.allDocs}</Drawer.Title>
              </Drawer.Header>
              <Drawer.Body>
                <Sidebar label={t.docs} groups={groups} activeHref={activeHref} />
              </Drawer.Body>
            </Drawer.Content>
          </Drawer.Root>

          <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
            <nav aria-label="Breadcrumb" className="wild-meta flex flex-wrap items-center gap-2">
              <a href={localeHref(locale)} className="hover:text-[var(--rw-strong)] hover:underline">
                {t.home}
              </a>
              <span>/</span>
              <a href={localeHref(locale, 'docs')} className="hover:text-[var(--rw-strong)] hover:underline">
                {t.docs}
              </a>
              <span>/</span>
              <span className="text-[var(--rw-strong)]">{doc.title}</span>
            </nav>
            <Badge tone="neutral">{`v${version}`}</Badge>
          </div>

          <h1 className="wild-h1 mt-2 mb-6">{doc.title}</h1>

          <ReadingToolbar
            locale={locale}
            readMinutes={doc.readMinutes}
            focus={focus}
            onToggleFocus={() => setFocus((v) => !v)}
          />

          <ProseContent html={doc.html} copyLabel={t.copy} copiedLabel={t.copied} />

          <nav className="mt-12 grid gap-4 border-t-2 border-[var(--rw-grid)] pt-6 sm:grid-cols-2">
            {prevDoc ? (
              <a
                href={localeHref(locale, 'docs/' + prevDoc.slug)}
                className="wild-card-link p-4"
              >
                <span className="wild-meta flex items-center gap-1">
                  <ChevronLeft className="h-3.5 w-3.5" /> {t.prevDoc}
                </span>
                <span className="mt-1.5 text-sm font-bold text-[var(--rw-strong)]">
                  {prevDoc.title}
                </span>
              </a>
            ) : (
              <span />
            )}
            {nextDoc ? (
              <a
                href={localeHref(locale, 'docs/' + nextDoc.slug)}
                className="wild-card-link p-4 text-right"
              >
                <span className="wild-meta flex items-center justify-end gap-1">
                  {t.nextDoc} <ChevronRight className="h-3.5 w-3.5" />
                </span>
                <span className="mt-1.5 text-sm font-bold text-[var(--rw-strong)]">
                  {nextDoc.title}
                </span>
              </a>
            ) : (
              <span />
            )}
          </nav>
        </article>

        {!focus && <TocRail title={t.onThisPage} headings={doc.headings} />}
      </div>
    </div>
  );
}
