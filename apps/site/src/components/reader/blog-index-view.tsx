'use client';

import { useMemo, useState } from 'react';
import { ArrowRight, Search } from 'lucide-react';
import { Badge, Button } from 'wild-ui';
import { BLOG_TOPIC_IDS, classifyBlogTopic, type BlogTopicId } from '../../lib/route-utils';
import { UI_STRINGS, localeHref } from '../../lib/site-config';
import type { BlogSummary, Locale } from '../../lib/site-types';

const TOPIC_STRING_KEY: Record<BlogTopicId, string> = {
  all: 'topicAll',
  releases: 'topicReleases',
  workflow: 'topicWorkflow',
  memory: 'topicMemory',
  clients: 'topicClients',
  quality: 'topicQuality',
};

export function BlogIndexView({
  locale,
  posts,
  title,
  subtitle,
  allTagsLabel,
  minReadLabel,
  readArticleLabel,
}: {
  locale: Locale;
  posts: BlogSummary[];
  title: string;
  subtitle: string;
  allTagsLabel: string;
  minReadLabel: string;
  readArticleLabel: string;
}) {
  const t = UI_STRINGS[locale];
  const [activeTopic, setActiveTopic] = useState<BlogTopicId>('all');
  const [query, setQuery] = useState('');

  const topicCounts = useMemo(() => {
    const counts: Record<BlogTopicId, number> = {
      all: posts.length,
      releases: 0,
      workflow: 0,
      memory: 0,
      clients: 0,
      quality: 0,
    };
    for (const post of posts) {
      counts[classifyBlogTopic(post)] += 1;
    }
    return counts;
  }, [posts]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return posts.filter((post) => {
      if (activeTopic !== 'all' && classifyBlogTopic(post) !== activeTopic) {
        return false;
      }
      if (!q) return true;
      return (
        post.title.toLowerCase().includes(q) ||
        post.description.toLowerCase().includes(q) ||
        post.tags.some((tag) => tag.toLowerCase().includes(q))
      );
    });
  }, [activeTopic, posts, query]);

  const topicLabel = (id: BlogTopicId): string => {
    if (id === 'all') return t.topicAll || allTagsLabel;
    return t[TOPIC_STRING_KEY[id]] || id;
  };

  const lead = filtered[0];
  const rest = filtered.slice(1);

  return (
    <main className="wild-container py-14">
      <div className="mb-10 max-w-3xl">
        <p className="wild-eyebrow">{t.blog}</p>
        <h1 className="wild-h1 mt-3">{title}</h1>
        <p className="wild-lede mt-4">{subtitle}</p>
      </div>

      <div className="mb-10 flex flex-col gap-4 border-y-2 border-[var(--rw-grid)] bg-[var(--rw-paper)] p-4 lg:flex-row lg:items-center lg:justify-between">
        <div className="flex flex-wrap items-center gap-2">
          {BLOG_TOPIC_IDS.map((topicId) => {
            const count = topicCounts[topicId];
            if (topicId !== 'all' && count === 0) return null;
            const active = activeTopic === topicId;
            return (
              <Button
                key={topicId}
                size="sm"
                variant={active ? 'primary' : 'outline'}
                onClick={() => setActiveTopic(topicId)}
              >
                <span>{topicLabel(topicId)}</span>
                <span className="ml-1.5 font-mono text-[11px] opacity-75">{count}</span>
              </Button>
            );
          })}
        </div>

        <div className="flex items-center gap-3">
          <label className="relative flex w-full items-center lg:w-64">
            <Search className="pointer-events-none absolute left-3 h-4 w-4 text-[var(--rw-muted)]" />
            <input
              type="search"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              placeholder={t.filterPosts}
              aria-label={t.filterPosts}
              className="h-9 w-full border-2 border-[var(--rw-strong)] bg-[var(--rw-surface)] pl-9 pr-3 text-sm text-[var(--rw-ink)] placeholder:text-[var(--rw-muted)] focus:outline-none focus:ring-2 focus:ring-[var(--rw-accent)]"
            />
          </label>
          <span className="wild-meta shrink-0">
            {`${filtered.length} ${t.showingPosts}`}
          </span>
        </div>
      </div>

      {lead ? (
        <a
          href={localeHref(locale, `blog/${lead.slug}`)}
          className="wild-card-link mb-10 block p-6 sm:p-8"
        >
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div className="flex flex-wrap items-center gap-2">
              <Badge tone="neutral">{t.featuredPost}</Badge>
              <Badge tone="neutral">{topicLabel(classifyBlogTopic(lead))}</Badge>
            </div>
            <span className="wild-meta">{`${lead.date} · ${lead.readMinutes} ${minReadLabel}`}</span>
          </div>
          <h2 className="wild-h2 mt-4">{lead.title}</h2>
          {lead.description ? (
            <p className="mt-3 max-w-3xl text-base leading-relaxed text-[var(--rw-muted)]">
              {lead.description}
            </p>
          ) : null}
          <div className="mt-6 flex flex-wrap items-center justify-between gap-4 border-t-2 border-[var(--rw-grid)] pt-4">
            <div className="flex flex-wrap gap-2">
              {lead.tags.slice(0, 3).map((tag) => (
                <Badge key={tag} tone="neutral">{tag}</Badge>
              ))}
            </div>
            <span className="inline-flex items-center gap-1.5 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-strong)]">
              {readArticleLabel} <ArrowRight size={14} />
            </span>
          </div>
        </a>
      ) : (
        <div className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-10 text-center">
          <p className="text-base font-medium text-[var(--rw-muted)]">{t.noPostsMatch}</p>
          <Button
            variant="outline"
            size="sm"
            className="mt-4"
            onClick={() => {
              setActiveTopic('all');
              setQuery('');
            }}
          >
            {t.resetFilter}
          </Button>
        </div>
      )}

      {rest.length > 0 ? (
        <div className="grid grid-cols-1 gap-6 md:grid-cols-2">
          {rest.map((post) => {
            const topic = topicLabel(classifyBlogTopic(post));
            return (
              <a
                key={post.slug}
                href={localeHref(locale, `blog/${post.slug}`)}
                className="wild-card-link p-6"
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <Badge tone="neutral">{topic}</Badge>
                  <span className="wild-meta">{`${post.date} · ${post.readMinutes} ${minReadLabel}`}</span>
                </div>
                <h2 className="wild-h3 mt-3.5 text-[var(--rw-strong)]">{post.title}</h2>
                {post.description ? (
                  <p className="mt-2.5 text-sm leading-relaxed text-[var(--rw-muted)] line-clamp-3">
                    {post.description}
                  </p>
                ) : null}
                <div className="mt-auto flex items-center justify-between gap-3 pt-5">
                  <span className="wild-meta truncate">
                    {post.tags[0] ? `#${post.tags[0]}` : ''}
                  </span>
                  <span className="inline-flex shrink-0 items-center gap-1 font-mono text-xs font-bold text-[var(--rw-strong)]">
                    {readArticleLabel} <ArrowRight size={14} />
                  </span>
                </div>
              </a>
            );
          })}
        </div>
      ) : null}
    </main>
  );
}
