'use client';

import { useState } from 'react';
import { ArrowLeft } from 'lucide-react';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { BlogItem, Locale } from '../../lib/site-types';
import { ReadingToolbar } from './reading-toolbar';
import { TocRail } from './toc-rail';
import { ProseContent } from './prose-content';

interface BlogPostViewProps {
  locale: Locale;
  post: BlogItem;
  related: BlogItem[];
}

export function BlogPostView({ locale, post, related }: BlogPostViewProps) {
  const [focus, setFocus] = useState(false);
  const t = UI_STRINGS[locale];

  return (
    <div className="mx-auto max-w-7xl px-4 py-8 sm:px-6 lg:px-8">
      <div
        className={
          focus
            ? 'mx-auto max-w-3xl'
            : 'mx-auto max-w-5xl grid gap-10 xl:max-w-6xl xl:grid-cols-[minmax(0,1fr)_230px]'
        }
      >
        <article className="min-w-0">
          <nav className="mb-4 flex items-center gap-2 text-xs text-rex-text-muted" aria-label="Breadcrumb">
            <a href={localeHref(locale)} className="hover:text-rex-text">
              {t.home}
            </a>
            <span>/</span>
            <a href={localeHref(locale, 'blog')} className="hover:text-rex-text">
              {t.blog}
            </a>
            <span>/</span>
            <span className="truncate text-rex-text">{post.title}</span>
          </nav>

          <a
            href={localeHref(locale, 'blog')}
            className="mb-5 inline-flex items-center gap-1.5 text-xs font-medium text-rex-blue hover:underline"
          >
            <ArrowLeft className="h-3.5 w-3.5" />
            <span>{t.backToBlog}</span>
          </a>

          <header className="mb-6">
            {post.tags.length > 0 && (
              <div className="mb-3 flex flex-wrap gap-1.5">
                {post.tags.map((tag) => (
                  <span
                    key={tag}
                    className="rounded-full border border-rex-border bg-rex-panel px-2.5 py-0.5 text-[11px] font-medium text-rex-text-body"
                  >
                    {tag}
                  </span>
                ))}
              </div>
            )}

            <h1 className="font-rex-display text-3xl font-bold tracking-tight text-rex-text sm:text-4xl">
              {post.title}
            </h1>

            {post.description && (
              <p className="mt-3 text-base leading-relaxed text-rex-text-muted">
                {post.description}
              </p>
            )}

            <div className="mt-4 flex flex-wrap items-center gap-3 text-xs text-rex-text-muted">
              <strong className="font-medium text-rex-text">RexAI Team</strong>
              {post.date && <time dateTime={post.date}>{post.date}</time>}
            </div>
          </header>

          <div className="mb-8">
            <ReadingToolbar
              readMinutes={post.readMinutes}
              minReadLabel={t.minRead}
              focusLabel={t.focusMode}
              exitFocusLabel={t.exitFocus}
              focus={focus}
              onToggleFocus={() => setFocus((v) => !v)}
            />
          </div>

          <ProseContent html={post.html} copyLabel={t.copy} copiedLabel={t.copied} />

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

          {related.length > 0 && (
            <section className="mt-12 border-t border-rex-border pt-8" aria-label={t.relatedReading}>
              <h2 className="mb-4 font-rex-display text-lg font-bold text-rex-text">
                {t.relatedReading}
              </h2>
              <div className="grid gap-4 sm:grid-cols-2">
                {related.map((item) => (
                  <a
                    key={item.slug}
                    href={localeHref(locale, `blog/${item.slug}`)}
                    className="group rounded-rex-md border border-rex-border bg-rex-bg-elevated p-4 transition-colors hover:border-rex-blue"
                  >
                    <span className="text-[11px] font-medium text-rex-blue">{item.category}</span>
                    <p className="mt-1 text-sm font-semibold text-rex-text group-hover:text-rex-blue">
                      {item.title}
                    </p>
                  </a>
                ))}
              </div>
            </section>
          )}
        </article>

        {!focus && <TocRail title={t.onThisPage} headings={post.headings} />}
      </div>
    </div>
  );
}
