import { ArrowRight, BookOpen, Clock } from 'lucide-react';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';

interface DocsIndexViewProps {
  locale: Locale;
  version: string;
  allDocs: DocItem[];
  introDoc?: DocItem | null;
}

export function DocsIndexView({
  locale,
  version,
  allDocs,
  introDoc,
}: DocsIndexViewProps) {
  const t = UI_STRINGS[locale];
  const bySlug = new Map(
    allDocs.filter((d) => d.slug !== 'index').map((d) => [d.slug, d]),
  );
  const assigned = new Set<string>();

  const sections: Array<{ id: string; title: string; items: DocItem[] }> = [];
  for (const group of DOC_GROUPS) {
    const items: DocItem[] = [];
    for (const slug of group.slugs) {
      const doc = bySlug.get(slug);
      if (doc) {
        items.push(doc);
        assigned.add(slug);
      }
    }
    if (items.length > 0) {
      sections.push({ id: group.id, title: group.titles[locale], items });
    }
  }

  const remaining = allDocs.filter((d) => d.slug !== 'index' && !assigned.has(d.slug));
  if (remaining.length > 0) {
    sections.push({ id: 'more', title: t.more, items: remaining });
  }

  return (
    <main className="mx-auto max-w-6xl px-4 py-10 sm:px-6 lg:px-8">
      <div className="mb-10 max-w-3xl">
        <div className="inline-flex items-center gap-2 rounded-full border border-rex-border bg-rex-panel px-3 py-1 text-xs font-medium text-rex-text-muted">
          <BookOpen className="h-3.5 w-3.5 text-rex-blue" />
          <span>{t.docs}</span>
          <span className="font-rex-mono font-semibold text-rex-blue">v{version}</span>
        </div>
        <h1 className="mt-4 font-rex-display text-3xl sm:text-4xl font-bold tracking-tight text-rex-text">
          {introDoc?.title || t.docsTitle}
        </h1>
        <p className="mt-3 text-base leading-relaxed text-rex-text-muted">
          {introDoc?.description || t.docsSubtitle}
        </p>
      </div>

      <div className="space-y-10">
        {sections.map((section) => (
          <section key={section.id}>
            <h2 className="mb-4 font-rex-display text-xl font-bold text-rex-text">
              {section.title}
            </h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {section.items.map((doc) => (
                <a
                  key={doc.slug}
                  href={localeHref(locale, `docs/${doc.slug}`)}
                  className="group flex flex-col justify-between rounded-rex-md border border-rex-border bg-rex-bg-elevated p-5 transition-all hover:border-rex-blue/50 hover:shadow-sm"
                >
                  <div>
                    <div className="flex items-start justify-between gap-2">
                      <h3 className="font-rex-display text-base font-semibold text-rex-text group-hover:text-rex-blue transition-colors">
                        {doc.title}
                      </h3>
                      <ArrowRight className="mt-0.5 h-4 w-4 shrink-0 text-rex-text-soft group-hover:text-rex-blue group-hover:translate-x-0.5 transition-all" />
                    </div>
                    {doc.description ? (
                      <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-rex-text-muted">
                        {doc.description}
                      </p>
                    ) : null}
                  </div>
                  <div className="mt-4 flex items-center gap-1.5 text-[11px] text-rex-text-soft">
                    <Clock className="h-3 w-3" />
                    <span>
                      {doc.readMinutes} {t.minRead}
                    </span>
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
