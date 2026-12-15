'use client';

import { useMemo, useState } from 'react';
import { ChevronLeft, ChevronRight, PanelLeft, X } from 'lucide-react';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

interface DocsShellProps {
  locale: Locale;
  version: string;
  doc: DocItem;
  allDocs: DocItem[];
  prevDoc: DocItem | null;
  nextDoc: DocItem | null;
}

export function DocsShell({
  locale,
  version,
  doc,
  allDocs,
  prevDoc,
  nextDoc,
}: DocsShellProps) {
  const [focus, setFocus] = useState(false);
  const [sidebarOpen, setSidebarOpen] = useState(true);
  const [mobileDrawer, setMobileDrawer] = useState(false);
  const [filter, setFilter] = useState('');

  const t = UI_STRINGS[locale];

  const groupedSections = useMemo(() => {
    const q = filter.trim().toLowerCase();
    const list = allDocs.filter((d) => d.slug !== 'index');
    const bySlug = new Map(list.map((d) => [d.slug, d]));
    const assigned = new Set<string>();
    const sections: Array<{ id: string; label: string; items: DocItem[] }> = [];

    for (const group of DOC_GROUPS) {
      const items: DocItem[] = [];
      for (const slug of group.slugs) {
        const item = bySlug.get(slug);
        if (!item) continue;
        assigned.add(slug);
        if (!q || item.title.toLowerCase().includes(q) || item.slug.includes(q)) {
          items.push(item);
        }
      }
      if (items.length > 0) {
        sections.push({ id: group.id, label: group.titles[locale], items });
      }
    }

    const rest = list.filter(
      (d) =>
        !assigned.has(d.slug) &&
        (!q || d.title.toLowerCase().includes(q) || d.slug.includes(q)),
    );
    if (rest.length > 0) {
      sections.push({ id: 'more', label: t.more, items: rest });
    }
    return sections;
  }, [allDocs, filter, locale, t.more]);

  const showSidebar = !focus && sidebarOpen;

  const sidebarNav = (
    <div className="flex h-full flex-col">
      <div className="border-b border-rex-border p-3">
        <a
          href={localeHref(locale, 'docs')}
          className="mb-2.5 block text-xs font-semibold text-rex-blue hover:underline"
        >
          ← {t.allDocs}
        </a>
        <input
          type="search"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          placeholder={t.filterSidebar}
          aria-label={t.filterSidebar}
          className="w-full rounded-rex-sm border border-rex-border bg-rex-bg-elevated px-2.5 py-1.5 text-xs text-rex-text outline-none placeholder:text-rex-text-soft focus:border-rex-blue"
        />
      </div>

      <nav className="flex-1 overflow-y-auto p-3 space-y-5" aria-label={t.docs}>
        {groupedSections.length === 0 && (
          <p className="text-xs text-rex-text-muted px-2 py-4">{t.noMatch}</p>
        )}
        {groupedSections.map((group) => (
          <div key={group.id}>
            <p className="mb-1.5 px-2 text-[11px] font-semibold uppercase tracking-wider text-rex-text-soft">
              {group.label}
            </p>
            <ul className="space-y-0.5">
              {group.items.map((item) => {
                const active = item.slug === doc.slug;
                return (
                  <li key={item.slug}>
                    <a
                      href={localeHref(locale, `docs/${item.slug}`)}
                      aria-current={active ? 'page' : undefined}
                      onClick={() => setMobileDrawer(false)}
                      className={`block rounded-rex-sm px-2.5 py-1.5 text-xs leading-5 transition-colors ${
                        active
                          ? 'bg-rex-blue/10 font-semibold text-rex-blue'
                          : 'text-rex-text-body hover:bg-rex-panel-soft hover:text-rex-text'
                      }`}
                    >
                      {item.title}
                    </a>
                  </li>
                );
              })}
            </ul>
          </div>
        ))}
      </nav>

      <div className="border-t border-rex-border px-4 py-2.5 text-[11px] font-rex-mono text-rex-text-soft">
        AIOS · v{version} · {t.localFirstBadge}
      </div>
    </div>
  );

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <div
        className={
          focus
            ? 'mx-auto max-w-3xl'
            : showSidebar
              ? 'grid gap-8 lg:grid-cols-[250px_minmax(0,1fr)] xl:grid-cols-[250px_minmax(0,1fr)_220px]'
              : 'grid gap-8 xl:grid-cols-[minmax(0,1fr)_220px]'
        }
      >
        {showSidebar && (
          <aside className="hidden lg:block sticky top-20 h-[calc(100vh-6rem)] rounded-rex-md border border-rex-border bg-rex-panel overflow-hidden">
            {sidebarNav}
          </aside>
        )}

        {mobileDrawer && (
          <div className="fixed inset-0 z-50 flex lg:hidden">
            <div
              className="fixed inset-0 bg-black/50"
              onClick={() => setMobileDrawer(false)}
              aria-hidden="true"
            />
            <aside className="relative z-10 h-full w-72 max-w-[85vw] border-r border-rex-border bg-rex-panel">
              <div className="flex justify-end p-2 border-b border-rex-border">
                <button
                  type="button"
                  onClick={() => setMobileDrawer(false)}
                  aria-label="Close navigation"
                  className="rounded p-1 text-rex-text-muted hover:text-rex-text cursor-pointer"
                >
                  <X className="h-4 w-4" />
                </button>
              </div>
              {sidebarNav}
            </aside>
          </div>
        )}

        <article className="min-w-0">
          <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
            <div className="flex items-center gap-2">
              {!focus && (
                <>
                  <button
                    type="button"
                    onClick={() => setMobileDrawer(true)}
                    className="inline-flex lg:hidden h-8 items-center gap-1.5 rounded-rex-sm border border-rex-border bg-rex-panel px-2.5 text-xs text-rex-text-muted hover:text-rex-text cursor-pointer"
                  >
                    <PanelLeft className="h-3.5 w-3.5" />
                    <span>{t.allDocs}</span>
                  </button>
                  <button
                    type="button"
                    onClick={() => setSidebarOpen((v) => !v)}
                    className="hidden lg:inline-flex h-8 items-center gap-1.5 rounded-rex-sm border border-rex-border bg-rex-panel px-2.5 text-xs text-rex-text-muted hover:text-rex-text cursor-pointer"
                  >
                    <PanelLeft className="h-3.5 w-3.5" />
                    <span>{t.docs}</span>
                  </button>
                </>
              )}
              <span className="text-xs font-semibold uppercase tracking-wider text-rex-blue">
                {t.docs} · {locale.toUpperCase()}
              </span>
            </div>
          </div>

          <header className="mb-6">
            <h1 className="font-rex-display text-3xl font-bold tracking-tight text-rex-text sm:text-4xl">
              {doc.title}
            </h1>
            {doc.description && (
              <p className="mt-3 text-base leading-relaxed text-rex-text-muted">
                {doc.description}
              </p>
            )}
          </header>

          <div className="mb-8">
            <ReadingToolbar
              readMinutes={doc.readMinutes}
              minReadLabel={t.minRead}
              focusLabel={t.focusMode}
              exitFocusLabel={t.exitFocus}
              focus={focus}
              onToggleFocus={() => setFocus((v) => !v)}
            />
          </div>

          <ProseContent html={doc.html} copyLabel={t.copy} copiedLabel={t.copied} />

          <aside className="mt-10 rounded-rex-md border border-rex-border bg-rex-panel p-4">
            <a
              href="https://tool.rexai.top"
              target="_blank"
              rel="noopener noreferrer"
              className="flex items-center justify-between gap-4"
            >
              <div>
                <span className="text-[10px] font-semibold uppercase tracking-wider text-rex-text-soft">
                  {t.sponsor}
                </span>
                <p className="font-semibold text-sm text-rex-text">RexAI Tools</p>
                <p className="text-xs text-rex-text-muted">{t.sponsorToolDesc}</p>
              </div>
              <span className="text-xs font-medium text-rex-blue shrink-0">tool.rexai.top →</span>
            </a>
          </aside>

          <nav className="mt-8 grid gap-4 border-t border-rex-border pt-6 sm:grid-cols-2">
            {prevDoc ? (
              <a
                href={localeHref(locale, `docs/${prevDoc.slug}`)}
                className="group rounded-rex-md border border-rex-border bg-rex-bg-elevated p-4 transition-colors hover:border-rex-blue"
              >
                <span className="inline-flex items-center gap-1 text-xs text-rex-text-muted">
                  <ChevronLeft className="h-3.5 w-3.5" />
                  {t.prevDoc}
                </span>
                <p className="mt-1 text-sm font-semibold text-rex-text group-hover:text-rex-blue">
                  {prevDoc.title}
                </p>
              </a>
            ) : (
              <div />
            )}

            {nextDoc && (
              <a
                href={localeHref(locale, `docs/${nextDoc.slug}`)}
                className="group rounded-rex-md border border-rex-border bg-rex-bg-elevated p-4 text-right transition-colors hover:border-rex-blue"
              >
                <span className="inline-flex items-center gap-1 text-xs text-rex-text-muted">
                  {t.nextDoc}
                  <ChevronRight className="h-3.5 w-3.5" />
                </span>
                <p className="mt-1 text-sm font-semibold text-rex-text group-hover:text-rex-blue">
                  {nextDoc.title}
                </p>
              </a>
            )}
          </nav>
        </article>

        {!focus && <TocRail title={t.onThisPage} headings={doc.headings} />}
      </div>
    </div>
  );
}
