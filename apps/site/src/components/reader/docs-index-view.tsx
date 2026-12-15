'use client';

import { ArrowRight, BookOpen, Clock } from 'lucide-react';
import { Badge, Card, CardHeader, CardTitle, CardDescription, CardFooter } from 'wild-ui';
import { DOC_GROUPS, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { DocItem, Locale } from '../../lib/site-types';

export function DocsIndexView({ locale, version, allDocs, introDoc }: { locale: Locale; version: string; allDocs: DocItem[]; introDoc?: DocItem | null }) {
  const t = UI_STRINGS[locale];
  const nonIndexDocs = allDocs.filter((d) => d.slug !== 'index');
  const grouped = DOC_GROUPS.map((group) => ({
    ...group,
    docs: nonIndexDocs.filter((d) => group.slugs.includes(d.slug)),
  })).filter((g) => g.docs.length > 0);

  return (
    <main className="wild-container py-12">
      <div className="mb-10">
        <h1 className="text-3xl font-bold tracking-tight">{t.docsTitle}</h1>
        {introDoc && (
          <p className="mt-2 text-muted-foreground">{introDoc.description}</p>
        )}
      </div>
      {grouped.map((group, gi) => (
        <section key={group.id} className="mb-10">
          <h2 className="mb-4 flex items-center gap-2 text-xl font-semibold">
            <span className="flex h-7 w-7 items-center justify-center rounded-full bg-primary/10 text-sm font-bold text-primary">{gi + 1}</span>
            {group.titles[locale]}
          </h2>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {group.docs.map((doc) => (
              <Card key={doc.slug} className="group relative transition-shadow hover:shadow-md">
                <a href={localeHref(locale, `docs/${doc.slug}`)} className="absolute inset-0 z-10" aria-label={doc.title} />
                <CardHeader>
                  <div className="flex items-center gap-2">
                    <BookOpen className="h-4 w-4 text-primary" />
                    <Badge tone="neutral">{version}</Badge>
                  </div>
                  <CardTitle>{doc.title}</CardTitle>
                  <CardDescription>{doc.description}</CardDescription>
                </CardHeader>
                <CardFooter className="flex items-center justify-between">
                  <span className="flex items-center gap-1 text-xs text-muted-foreground">
                    <Clock className="h-3 w-3" />
                    {`${doc.readMinutes} ${t.minRead}`}
                  </span>
                  <ArrowRight className="h-4 w-4 text-primary opacity-0 transition-opacity group-hover:opacity-100" />
                </CardFooter>
              </Card>
            ))}
          </div>
        </section>
      ))}
    </main>
  );
}
