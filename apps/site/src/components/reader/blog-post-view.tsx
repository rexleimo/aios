'use client';

import { useState } from 'react';
import { ArrowLeft, ArrowRight } from 'lucide-react';
import { Badge, Button } from 'wild-ui';
import { classifyBlogTopic } from '../../lib/route-utils';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { BlogItem, BlogSummary, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

export function BlogPostView({
  locale,
  post,
  related,
}: {
  locale: Locale;
  post: BlogItem;
  related: BlogSummary[];
}) {
  const t = UI_STRINGS[locale];
  const [focus, setFocus] = useState(false);

  return (
    <main className="wild-container py-12">
      <nav aria-label="Breadcrumb" className="wild-meta mb-5 flex flex-wrap items-center gap-2">
        <a href={localeHref(locale)} className="hover:text-[var(--rw-strong)] hover:underline">
          {t.home}
        </a>
        <span>/</span>
        <a href={localeHref(locale, 'blog')} className="hover:text-[var(--rw-strong)] hover:underline">
          {t.blog}
        </a>
        <span>/</span>
        <span className="text-[var(--rw-strong)]">{post.title}</span>
      </nav>

      <Button variant="outline" size="sm" className="mb-6" render={<a href={localeHref(locale, 'blog')} />}>
        <ArrowLeft className="h-4 w-4 shrink-0" />
        {t.backToBlog}
      </Button>

      <div className={focus ? 'mx-auto max-w-[74ch]' : 'grid gap-8 items-start xl:grid-cols-[minmax(0,1fr)_240px]'}>
        <article className="wild-article min-w-0">
          <div className="mb-4 flex flex-wrap items-center gap-3">
            {post.category ? <Badge tone="neutral">{post.category}</Badge> : null}
            <time className="wild-meta">{post.date}</time>
          </div>

          <h1 className="wild-h1 mt-2 mb-5">{post.title}</h1>

          {post.tags.length > 0 ? (
            <div className="mb-6 flex flex-wrap gap-2">
              {post.tags.slice(0, 4).map((tag) => (
                <Badge key={tag} tone="neutral">{tag}</Badge>
              ))}
            </div>
          ) : null}

          <ReadingToolbar
            locale={locale}
            readMinutes={post.readMinutes}
            focus={focus}
            onToggleFocus={() => setFocus((v) => !v)}
          />

          <ProseContent html={post.html} copyLabel={t.copy} copiedLabel={t.copied} />
        </article>

        {!focus && <TocRail title={t.onThisPage} headings={post.headings} />}
      </div>

      {related.length > 0 ? (
        <section className="mt-14">
          <h2 className="wild-h2 mb-6">{t.relatedReading}</h2>
          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {related.map((item) => (
              <a
                key={item.slug}
                href={localeHref(locale, `blog/${item.slug}`)}
                className="wild-card-link p-5"
              >
                <div className="flex items-center justify-between gap-2">
                  <Badge tone="neutral">{classifyBlogTopic(item)}</Badge>
                  <span className="wild-meta">{item.date}</span>
                </div>
                <h3 className="wild-h3 mt-3">{item.title}</h3>
                {item.description ? (
                  <p className="mt-2 text-sm leading-relaxed text-[var(--rw-muted)] line-clamp-2">
                    {item.description}
                  </p>
                ) : null}
                <span className="mt-auto inline-flex items-center gap-1 pt-4 font-mono text-xs font-bold text-[var(--rw-strong)]">
                  {t.readArticle} <ArrowRight size={14} />
                </span>
              </a>
            ))}
          </div>
        </section>
      ) : null}
    </main>
  );
}
