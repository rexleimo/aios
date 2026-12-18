'use client';

import { ArrowRight, BookOpen, Clock } from 'lucide-react';
import { Badge } from 'wild-ui';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';

export function DocsIndexView({
  locale,
  version,
  allDocs,
  introDoc,
}: {
  locale: Locale;
  version: string;
  allDocs: DocItem[];
  introDoc?: DocItem | null;
}) {
  const t = UI_STRINGS[locale];
  const nonIndexDocs = allDocs.filter((d) => d.slug !== 'index');
  const grouped = DOC_GROUPS.map((group) => ({
    ...group,
    docs: group.slugs
      .map((slug) => nonIndexDocs.find((d) => d.slug === slug))
      .filter((d): d is DocItem => Boolean(d)),
  })).filter((g) => g.docs.length > 0);

  return (
    <main className="wild-container py-14">
      <div className="mb-12 max-w-3xl">
        <div className="flex flex-wrap items-center gap-3">
          <span className="wild-eyebrow">{t.docs}</span>
          <Badge tone="neutral">v{version}</Badge>
        </div>
        <h1 className="wild-h1 mt-3">{t.docsTitle}</h1>
        <p className="wild-lede mt-4">{introDoc?.description || t.docsSubtitle}</p>
      </div>

      <div className="space-y-12">
        {grouped.map((group, gi) => (
          <section key={group.id}>
            <div className="mb-6 flex flex-wrap items-center justify-between gap-3 border-b-2 border-[var(--rw-grid)] pb-3">
              <div className="flex items-center gap-3">
                <span className="wild-section-num">{String(gi + 1).padStart(2, '0')}</span>
                <h2 className="wild-h2">{group.titles[locale]}</h2>
              </div>
              <span className="wild-meta">{`${group.docs.length}`}</span>
            </div>

            <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {group.docs.map((doc) => (
                <a
                  key={doc.slug}
                  href={localeHref(locale, `docs/${doc.slug}`)}
                  className="wild-card-link p-5"
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="inline-flex items-center gap-1.5 font-mono text-xs font-bold text-[var(--rw-muted)]">
                      <BookOpen className="h-3.5 w-3.5 text-[var(--rw-strong)]" />
                      <span>{`v${version}`}</span>
                    </span>
                    <ArrowRight className="h-4 w-4 text-[var(--rw-strong)]" />
                  </div>
                  <h3 className="wild-h3 mt-3">{doc.title}</h3>
                  {doc.description ? (
                    <p className="mt-2 text-sm leading-relaxed text-[var(--rw-muted)] line-clamp-3">
                      {doc.description}
                    </p>
                  ) : null}
                  <div className="mt-auto flex items-center gap-1.5 pt-4 font-mono text-xs text-[var(--rw-muted)]">
                    <Clock className="h-3.5 w-3.5" />
                    <span>{`${doc.readMinutes} ${t.minRead}`}</span>
                  </div>
                </a>
              ))}
            </div>
          </section>
        ))}
      </div>
    </main>
  );
}
