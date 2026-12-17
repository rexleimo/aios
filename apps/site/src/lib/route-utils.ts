import { DOC_GROUPS, NON_DEFAULT_LOCALES } from './site-config';
import type { BlogItem, BlogSummary, DocItem, Locale } from './site-types';

export const THEME_INIT_SCRIPT = `(function(){var d=document.documentElement;var t=localStorage.getItem('wild-theme');if(!t)t=window.matchMedia('(prefers-color-scheme:dark)').matches?'dark':'light';d.dataset.rwTheme=t;var w=localStorage.getItem('wild-wildness')||'wild';d.dataset.rwWildness=w;d.dataset.rwRecipe='product'})()`;

export function parseNonDefaultLocale(
  raw: string,
): Exclude<Locale, "en"> | null {
  return (NON_DEFAULT_LOCALES as readonly string[]).includes(raw)
    ? (raw as Exclude<Locale, "en">)
    : null;
}

export function getOrderedDocs(allDocs: DocItem[]): DocItem[] {
  const filtered = allDocs.filter((d: DocItem) => d.slug !== "index");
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
