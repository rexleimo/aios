`use client`

import { ArrowRight, BookOpen, Clock } from "lucide-react";
import { Badge, Card, CardHeader, CardTitle, CardDescription, CardFooter } from "wild-ui";
import { DOC_GROUPS, UI_STRINGS, localeHref } from "../../lib/site-config";
import type { DocItem, Locale } from "../../lib/site-types";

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
  const nonIndexDocs = allDocs.filter((d) => d.slug !== "index");

  return (
    <div className="mx-auto max-w-6xl px-4 py-12">
      <header className="mb-16 border-b border-[var(--rw-outline)] pb-8">
        <div className="flex items-center gap-3 mb-2">
          <BookOpen className="h-8 w-8 text-[var(--rw-accent)]" />
          <span className="text-sm font-mono uppercase tracking-widest text-[var(--rw-muted)]">
            {version}
          </span>
        </div>
        <h1 className="text-5xl font-bold tracking-tight text-[var(--rw-ink)]">
          {t["docsTitle"]}
        </h1>
        {introDoc && (
          <p className="mt-4 max-w-2xl text-lg text-[var(--rw-muted)]">
            {introDoc.description}
          </p>
        )}
      </header>

      {DOC_GROUPS.map((group, groupIndex) => {
        const groupDocs = nonIndexDocs.filter((doc: DocItem) =>
          (group.slugs as string[]).includes(doc.slug)
        );
        if (groupDocs.length === 0) return null;

        return (
          <section key={group.id} className="mb-14">
            <div className="flex items-baseline gap-4 mb-6">
              <span className="text-3xl font-mono font-bold text-[var(--rw-accent)] opacity-60">
                {String(groupIndex + 1).padStart(2, "0")}
              </span>
              <h2 className="text-2xl font-semibold text-[var(--rw-ink)]">
                {group.titles[locale]}
              </h2>
            </div>

            <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
              {groupDocs.map((doc: DocItem) => (
                <Card
                  key={doc.slug}
                  render={<a href={localeHref(locale, `docs/${doc.slug}`)} />}
                  className="flex h-full flex-col justify-between border border-[var(--rw-outline)] bg-[var(--rw-paper)] transition-colors hover:border-[var(--rw-accent)]"
                >
                  <CardHeader>
                    <CardTitle className="text-base font-semibold text-[var(--rw-ink)]">
                      {doc.title}
                    </CardTitle>
                    {doc.description && (
                      <CardDescription className="text-sm text-[var(--rw-muted)]">
                        {doc.description}
                      </CardDescription>
                    )}
                  </CardHeader>
                  <CardFooter className="flex items-center justify-between pt-0">
                    <Badge tone="neutral">
                      <Clock className="mr-1 h-3 w-3" />
                      {(doc as any).readingTime} min
                    </Badge>
                    <ArrowRight className="h-4 w-4 text-[var(--rw-accent)]" />
                  </CardFooter>
                </Card>
              ))}
            </div>
          </section>
        );
      })}
    </div>
  );
}
