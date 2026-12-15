'use client';

import { useState } from 'react';
import { ArrowLeft } from 'lucide-react';
import { Badge, Button, Card, CardHeader, CardTitle, CardDescription } from 'wild-ui';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { BlogItem, BlogSummary, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

export function BlogPostView({ locale, post, related }: { locale: Locale; post: BlogItem; related: BlogSummary[] }) {
  const t = UI_STRINGS[locale];
  const [focus, setFocus] = useState(false);

  return (
    <main className="wild-container py-10">
      <nav className="wild-meta mb-4 flex flex-wrap items-center gap-1.5">
        <a href={localeHref(locale)}>{t.home}</a>
        <span>/</span>
        <a href={localeHref(locale, 'blog')}>{t.blog}</a>
        <span>/</span>
        <span>{post.title}</span>
      </nav>

      <Button variant="outline" size="sm" className="mb-6" render={<a href={localeHref(locale, 'blog')} />}>
        <ArrowLeft className="mr-1 h-4 w-4" />{t.backToBlog}
      </Button>

      <div className={focus ? 'mx-auto max-w-[74ch]' : 'grid gap-8 items-start xl:grid-cols-[minmax(0,1fr)_240px]'}>
        <article className="wild-article min-w-0">
          <div className="mb-3 flex flex-wrap items-center gap-3">
            {post.category && <Badge tone="neutral">{post.category}</Badge>}
            <time className="wild-meta">{post.date}</time>
          </div>

          <h1 className="wild-h1 mt-2 mb-4">{post.title}</h1>

          {post.tags.length > 0 && (
            <div className="mb-4 flex flex-wrap gap-1.5">
              {post.tags.map(tag => <Badge key={tag} tone="neutral">{tag}</Badge>)}
            </div>
          )}

          <ReadingToolbar locale={locale} readMinutes={post.readMinutes} focus={focus} onToggleFocus={() => setFocus(v => !v)} />

          <ProseContent html={post.html} copyLabel={t.copy} copiedLabel={t.copied} />
        </article>

        {!focus && <TocRail title={t.onThisPage} headings={post.headings} />}
      </div>

      {related.length > 0 && (
        <section className="mt-12">
          <h2 className="wild-h2 mb-4">{t.relatedReading}</h2>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {related.map(item => (
              <Card key={item.slug}>
                <CardHeader>
                  <CardTitle><a href={localeHref(locale, 'blog/' + item.slug)}>{item.title}</a></CardTitle>
                  <CardDescription>{item.description}</CardDescription>
                </CardHeader>
              </Card>
            ))}
          </div>
        </section>
      )}
    </main>
  );
}
