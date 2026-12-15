'use client';

import { useMemo, useState } from 'react';
import { ArrowRight } from 'lucide-react';
import { Badge, Button, Card, CardHeader, CardTitle, CardDescription, CardFooter } from 'wild-ui';
import { localeHref } from '../../lib/site-config';
import type { BlogSummary, Locale } from '../../lib/site-types';

export function BlogIndexView({ locale, posts, title, subtitle, allTagsLabel, minReadLabel, readArticleLabel }: { locale: Locale; posts: BlogSummary[]; title: string; subtitle: string; allTagsLabel: string; minReadLabel: string; readArticleLabel: string }) {
  const [activeTag, setActiveTag] = useState<string | null>(null);

  const tags = useMemo(() => Array.from(new Set(posts.flatMap((p) => p.tags))), [posts]);

  const filtered = useMemo(() => activeTag ? posts.filter((p) => p.tags.includes(activeTag)) : posts, [activeTag, posts]);

  const lead = filtered[0];
  const rest = filtered.slice(1);

  return (
    <main className="wild-container py-12">
      <h1 className="wild-h1">{title}</h1>
      <p className="wild-body mt-2 mb-6">{subtitle}</p>
      <div className="flex flex-wrap gap-2 mb-8">
        <Button size="xs" variant={activeTag === null ? "primary" : "outline"} onClick={() => setActiveTag(null)}>{allTagsLabel}</Button>
        {tags.map((tag) => (
          <Button key={tag} size="xs" variant={activeTag === tag ? "primary" : "outline"} onClick={() => setActiveTag(tag)}>{tag}</Button>
        ))}
      </div>
      {lead && (
        <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] mb-8">
          <CardHeader>
            <CardTitle>{lead.title}</CardTitle>
            <CardDescription>{lead.description}</CardDescription>
          </CardHeader>
          <CardFooter className="flex items-center justify-between">
            <div className="flex gap-1 flex-wrap">
              {lead.tags.map((t) => <Badge key={t} tone="neutral">{t}</Badge>)}
            </div>
            <span className="wild-caption">{`${lead.date} · ${lead.readMinutes} ${minReadLabel}`}</span>
          </CardFooter>
          <a href={localeHref(locale, 'blog/' + lead.slug)} className="inline-flex items-center gap-1 wild-link px-6 pb-4">
            {readArticleLabel} <ArrowRight size={14} />
          </a>
        </Card>
      )}
      <div className="grid grid-cols-1 md:grid-cols-2 gap-6">
        {rest.map((p) => (
          <Card key={p.slug} className="border-2 border-[var(--rw-outline)] bg-[var(--rw-paper)]">
            <CardHeader>
              <CardTitle>{p.title}</CardTitle>
              <CardDescription>{p.description}</CardDescription>
            </CardHeader>
          </Card>
        ))}
      </div>
    </main>
  );
}
