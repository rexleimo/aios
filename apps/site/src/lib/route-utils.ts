import { DOC_GROUPS, NON_DEFAULT_LOCALES } from './site-config';
import type { BlogItem, BlogSummary, DocItem, Locale } from './site-types';

export const THEME_INIT_SCRIPT = `(function(){var d=document.documentElement;d.dataset.rwTheme='light';d.dataset.rwWildness='wild';d.dataset.rwRecipe='product'})()`;

export type BlogTopicId = 'all' | 'releases' | 'workflow' | 'memory' | 'clients' | 'quality';

export const BLOG_TOPIC_IDS: readonly BlogTopicId[] = [
  'all',
  'releases',
  'workflow',
  'memory',
  'clients',
  'quality',
];

export function classifyBlogTopic(
  post: Pick<BlogSummary, 'title' | 'tags' | 'category' | 'slug'>,
): Exclude<BlogTopicId, 'all'> {
  const haystack = [post.slug, post.title, post.category, ...post.tags]
    .join(' ')
    .toLowerCase();

  if (/\brelease\b|v\d+\.\d+|changelog|发布/.test(haystack)) return 'releases';
  if (/contextdb|memory|memo|compression|token|压缩|记忆/.test(haystack)) return 'memory';
  if (/\bmcp\b|client|codex|claude|gemini|opencode|hermes|windows|tui|shell|客户端|multi-client/.test(haystack)) return 'clients';
  if (/benchmark|security|test|smoke|verify|guard|audit|quality|稳定|安全|基准|测试|验证/.test(haystack)) return 'quality';
  return 'workflow';
}

export function parseNonDefaultLocale(
  raw: string,
): Exclude<Locale, 'en'> | null {
  return (NON_DEFAULT_LOCALES as readonly string[]).includes(raw)
    ? (raw as Exclude<Locale, 'en'>)
    : null;
}

export function getOrderedDocs(allDocs: DocItem[]): DocItem[] {
  const filtered = allDocs.filter((d: DocItem) => d.slug !== 'index');
  const slugToDoc = new Map(filtered.map((d: DocItem) => [d.slug, d]));
  const ordered: DocItem[] = [];

  for (const group of DOC_GROUPS) {
    for (const slug of group.slugs) {
      const doc = slugToDoc.get(slug);
      if (doc) {
        ordered.push(doc);
        slugToDoc.delete(slug);
      }
    }
  }

  const remaining = filtered.filter((d: DocItem) => slugToDoc.has(d.slug));
  return [...ordered, ...remaining];
}

export function getDocNeighbors(
  allDocs: DocItem[],
  slug: string,
): { prevDoc: DocItem | null; nextDoc: DocItem | null } {
  const ordered = getOrderedDocs(allDocs);
  const idx = ordered.findIndex((d: DocItem) => d.slug === slug);

  if (idx === -1) return { prevDoc: null, nextDoc: null };

  return {
    prevDoc: idx > 0 ? ordered[idx - 1] : null,
    nextDoc: idx < ordered.length - 1 ? ordered[idx + 1] : null,
  };
}

export function toBlogSummary(post: BlogItem): BlogSummary {
  return {
    slug: post.slug,
    title: post.title,
    description: post.description,
    date: post.date,
    tags: post.tags,
    category: post.category,
    readMinutes: post.readMinutes,
  };
}

export function getRelatedPosts(
  allPosts: BlogItem[],
  currentSlug: string,
  tags: string[],
  limit = 3,
): BlogSummary[] {
  const tagSet = new Set(tags);

  return allPosts
    .filter((p: BlogItem) => p.slug !== currentSlug)
    .map((p: BlogItem) => ({
      post: p,
      overlap: p.tags.filter((t: string) => tagSet.has(t)).length,
    }))
    .sort((a: { post: BlogItem; overlap: number }, b: { post: BlogItem; overlap: number }) => b.overlap - a.overlap)
    .slice(0, limit)
    .map((entry: { post: BlogItem; overlap: number }): BlogSummary => toBlogSummary(entry.post));
}
