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
  const [focus, setFocus] = useState(false);
  const t = UI_STRINGS[locale];

  return (
    <div className="mx-auto max-w-6xl px-4 py-8">
      <nav className="mb-6 flex items-center gap-2 text-sm text-[var(--rw-muted)]">
        <a href={localeHref(locale, 'home')} className="hover:text-[var(--rw-accent)]">{t.home}</a>
        <span>/</span>
        <a href={localeHref(locale, 'blog')} className="hover:text-[var(--rw-accent)]">{t.blog}</a>
        <span>/</span>
        <span className="text-[var(--rw-ink)]">{post.title}</span>
      </nav>

      <Button render={<a href={localeHref(locale, 'blog')} />} variant="ghost" className="mb-6 gap-2">
        <ArrowLeft size={16} />
        {t.backToBlog}
      </Button>

      <div className={`grid gap-8 ${!focus ? 'lg:grid-cols-[1fr_240px]' : ''}`}>
        <article className="rounded-lg border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-6">
          <div className="mb-4 flex flex-wrap items-center gap-3">
            <Badge tone="danger">{post.category}</Badge>
            <time className="text-sm text-[var(--rw-muted)]">{post.date}</time>
          </div>

          <h1 className="mb-6 font-serif text-3xl font-bold text-[var(--rw-strong)]">
            {post.title}
          </h1>

          <div className="mb-6 flex flex-wrap gap-2">
            {post.tags.map((tag) => (
              <Badge key={tag} tone="neutral">{tag}</Badge>
            ))}
          </div>

          <ReadingToolbar locale={locale} readMinutes={post.readMinutes} focus={focus} onToggleFocus={() => setFocus((v) => !v)} />

          <ProseContent html={post.html} copyLabel={t.copy} copiedLabel={t.copied} />
        </article>

        {!focus && (
          <TocRail title={t.onThisPage} headings={post.headings} />
        )}
      </div>

      {related.length > 0 && (
        <section className="mt-12">
          <h2 className="mb-4 text-xl font-semibold text-[var(--rw-strong)]">{t.relatedPosts}</h2>
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {related.map((item) => (
              <Card key={item.slug} className="border border-[var(--rw-outline)] bg-[var(--rw-paper)]">
                <CardHeader>
                  <CardTitle className="text-base text-[var(--rw-ink)]">
                    <a href={localeHref(locale, `blog/${item.slug}`)} className="hover:text-[var(--rw-accent)]">
                      {item.title}
                    </a>
                  </CardTitle>
                  <CardDescription className="text-sm text-[var(--rw-muted)]">{item.date}</CardDescription>
                </CardHeader>
              </Card>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
