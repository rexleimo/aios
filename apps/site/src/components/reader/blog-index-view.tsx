'use client';
import { useMemo, useState } from 'react';
import { ArrowRight } from 'lucide-react';
import { Badge, Button, Card, CardHeader, CardTitle, CardDescription, CardFooter } from 'wild-ui';
import { localeHref } from '../../lib/site-config';
import type { BlogSummary, Locale } from '../../lib/site-types';

export function BlogIndexView({ locale, posts, title, subtitle, allTagsLabel, minReadLabel, readArticleLabel }: { locale: Locale; posts: BlogSummary[]; title: string; subtitle: string; allTagsLabel: string; minReadLabel: string; readArticleLabel: string }) {
  const [tag, setTag] = useState<string | null>(null);

  const topTags = useMemo(() => {
    const c = new Map<string, number>();
    posts.forEach(p => p.tags.forEach(t => c.set(t, (c.get(t) ?? 0) + 1)));
    return [...c.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([t]) => t);
  }, [posts]);

  const filtered = tag ? posts.filter(p => p.tags.includes(tag)) : posts;
  const lead = filtered[0];
  const rest = filtered.slice(1);

  return (
    <div className="mx-auto max-w-4xl px-4 py-10">
      <h1 className="text-3xl font-bold">{title}</h1>
      <p className="mt-2 text-[var(--rw-muted)]">{subtitle}</p>

      <div className="mt-6 flex flex-wrap gap-2">
        <Button variant={tag === null ? 'primary' : 'outline'} size="xs" onClick={() => setTag(null)}>
          {allTagsLabel}
        </Button>
        {topTags.map(t => (
          <Button key={t} variant={tag === t ? 'primary' : 'outline'} size="xs" onClick={() => setTag(tag === t ? null : t)}>
            {t}
          </Button>
        ))}
      </div>

      {lead && (
        <Card render={<a href={localeHref(locale, `blog/${lead.slug}`)} />} className="mt-8 mb-6 block border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
          <CardHeader>
            <Badge tone="danger">{lead.category}</Badge>
            <CardTitle className="mt-2 text-xl">{lead.title}</CardTitle>
            <CardDescription>{lead.description}</CardDescription>
          </CardHeader>
          <CardFooter className="flex items-center justify-between">
            <span className="text-xs text-[var(--rw-muted)]">{lead.date} · {minReadLabel.replace('{n}', String(lead.readMinutes))}</span>
            <span className="inline-flex items-center gap-1 text-sm font-medium">{readArticleLabel} <ArrowRight size={14} /></span>
          </CardFooter>
        </Card>
      )}

      <div className="grid gap-4 sm:grid-cols-2">
        {rest.map(p => (
          <Card key={p.slug} render={<a href={localeHref(locale, `blog/${p.slug}`)} />} className="block border-[var(--rw-border)] bg-[var(--rw-paper)]">
            <CardHeader>
              <Badge tone="danger">{p.category}</Badge>
              <CardTitle className="mt-2 text-lg">{p.title}</CardTitle>
              <CardDescription>{p.description}</CardDescription>
            </CardHeader>
            <CardFooter className="flex items-center justify-between">
              <span className="text-xs text-[var(--rw-muted)]">{p.date} · {minReadLabel.replace('{n}', String(p.readMinutes))}</span>
              <span className="inline-flex items-center gap-1 text-sm font-medium">{readArticleLabel} <ArrowRight size={14} /></span>
            </CardFooter>
          </Card>
        ))}
      </div>
    </div>
  );
}
