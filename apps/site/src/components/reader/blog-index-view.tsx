'use client';

import { useMemo, useState } from 'react';
import { ArrowRight, Clock } from 'lucide-react';
import { localeHref } from '../../lib/site-config';
import type { BlogItem, Locale } from '../../lib/site-types';

interface BlogIndexViewProps {
  locale: Locale;
  posts: BlogItem[];
  title: string;
  subtitle: string;
  allTagsLabel: string;
  minReadLabel: string;
  readArticleLabel: string;
}

export function BlogIndexView({
  locale,
  posts,
  title,
  subtitle,
  allTagsLabel,
  minReadLabel,
  readArticleLabel,
}: BlogIndexViewProps) {
  const [activeTag, setActiveTag] = useState<string | null>(null);

  const uniqueTags = useMemo(() => {
    const counts = new Map<string, number>();
    posts.forEach((p) =>
      p.tags.forEach((t) => counts.set(t, (counts.get(t) ?? 0) + 1)),
    );
    return [...counts.entries()]
      .sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
      .slice(0, 12)
      .map(([tag]) => tag);
  }, [posts]);

  const heroPost = posts[0];
  const filteredPosts = useMemo(() => {
    if (!activeTag) return posts;
    return posts.filter((p) => p.tags.includes(activeTag));
  }, [posts, activeTag]);
  const gridPosts = activeTag ? filteredPosts : filteredPosts.slice(1);

  return (
    <section className="mx-auto max-w-6xl px-4 py-12 sm:px-6 lg:px-8">
      <header className="mb-10 max-w-3xl">
        <h1 className="font-rex-display text-3xl font-bold tracking-tight text-rex-text sm:text-4xl">
          {title}
        </h1>
        <p className="mt-3 text-base leading-relaxed text-rex-text-muted">{subtitle}</p>
      </header>

      {heroPost && (
        <a
          href={localeHref(locale, `blog/${heroPost.slug}`)}
          className="group mb-10 block rounded-rex-lg border border-rex-border bg-rex-panel p-6 sm:p-8 transition-colors hover:border-rex-blue"
        >
          <div className="flex flex-wrap items-center gap-3 text-xs text-rex-text-muted">
            {heroPost.date && <time dateTime={heroPost.date}>{heroPost.date}</time>}
            <span className="inline-flex items-center gap-1">
              <Clock className="h-3.5 w-3.5" aria-hidden="true" />
              {heroPost.readMinutes} {minReadLabel}
            </span>
          </div>
          {heroPost.tags.length > 0 && (
            <div className="mt-3 flex flex-wrap gap-1.5">
              {heroPost.tags.map((tag) => (
                <span
                  key={tag}
                  className="rounded-full border border-rex-border bg-rex-bg-elevated px-2.5 py-0.5 text-[11px] font-medium text-rex-text-body"
                >
                  {tag}
                </span>
              ))}
            </div>
          )}
          <h2 className="mt-4 font-rex-display text-2xl font-bold text-rex-text group-hover:text-rex-blue transition-colors">
            {heroPost.title}
          </h2>
          {heroPost.description && (
            <p className="mt-2.5 max-w-3xl text-sm leading-relaxed text-rex-text-body">
              {heroPost.description}
            </p>
          )}
          <span className="mt-4 inline-flex items-center gap-1.5 text-xs font-semibold text-rex-blue">
            {readArticleLabel}
            <ArrowRight className="h-3.5 w-3.5 transition-transform group-hover:translate-x-0.5" />
          </span>
        </a>
      )}

      {uniqueTags.length > 0 && (
        <nav className="mb-8 flex flex-wrap items-center gap-2" aria-label={allTagsLabel}>
          <button
            type="button"
            onClick={() => setActiveTag(null)}
            className={`rounded-full px-3.5 py-1 text-xs font-medium border transition-colors cursor-pointer ${
              activeTag === null
                ? 'border-rex-blue bg-rex-blue text-white'
                : 'border-rex-border bg-rex-panel text-rex-text-muted hover:text-rex-text'
            }`}
          >
            {allTagsLabel}
          </button>
          {uniqueTags.map((tag) => (
            <button
              key={tag}
              type="button"
              onClick={() => setActiveTag(tag === activeTag ? null : tag)}
              className={`rounded-full px-3.5 py-1 text-xs font-medium border transition-colors cursor-pointer ${
                activeTag === tag
                  ? 'border-rex-blue bg-rex-blue text-white'
                  : 'border-rex-border bg-rex-panel text-rex-text-muted hover:text-rex-text'
              }`}
            >
              {tag}
            </button>
          ))}
        </nav>
      )}

      <div className="grid gap-5 md:grid-cols-2">
        {gridPosts.map((post) => (
          <a
            key={post.slug}
            href={localeHref(locale, `blog/${post.slug}`)}
            className="group flex flex-col justify-between rounded-rex-md border border-rex-border bg-rex-bg-elevated p-5 transition-colors hover:border-rex-blue"
          >
            <div>
              <div className="flex items-center gap-3 text-xs text-rex-text-muted">
                {post.date && <time dateTime={post.date}>{post.date}</time>}
                <span className="inline-flex items-center gap-1">
                  <Clock className="h-3 w-3" aria-hidden="true" />
                  {post.readMinutes} {minReadLabel}
                </span>
              </div>
              <h3 className="mt-2 font-rex-display text-lg font-semibold text-rex-text group-hover:text-rex-blue transition-colors">
                {post.title}
              </h3>
              {post.description && (
                <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-rex-text-muted">
                  {post.description}
                </p>
              )}
            </div>
            {post.tags.length > 0 && (
              <div className="mt-4 flex flex-wrap gap-1.5">
                {post.tags.slice(0, 4).map((tag) => (
                  <span
                    key={tag}
                    className="rounded bg-rex-panel-soft px-2 py-0.5 text-[10px] font-medium text-rex-text-muted"
                  >
                    {tag}
                  </span>
                ))}
              </div>
            )}
          </a>
        ))}
      </div>
    </section>
  );
}
