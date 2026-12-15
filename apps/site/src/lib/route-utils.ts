import { DOC_GROUPS, NON_DEFAULT_LOCALES } from './site-config';
import type { BlogItem, DocItem, Locale } from './site-types';

export const THEME_INIT_SCRIPT = `(function(){try{var s=localStorage.getItem("rex-theme");var t=s==="dark"||s==="light"?s:(window.matchMedia("(prefers-color-scheme: dark)").matches?"dark":"light");document.documentElement.dataset.rexTheme=t;}catch(_){document.documentElement.dataset.rexTheme="light";}})();`;

export function parseNonDefaultLocale(raw: string): Exclude<Locale, 'en'> | null {
  return (NON_DEFAULT_LOCALES as readonly string[]).includes(raw)
    ? (raw as Exclude<Locale, 'en'>)
    : null;
}

export function getOrderedDocs(allDocs: DocItem[]): DocItem[] {
  const list = allDocs.filter((d) => d.slug !== 'index');
  const bySlug = new Map(list.map((d) => [d.slug, d]));
  const ordered: DocItem[] = [];
  const seen = new Set<string>();

  for (const group of DOC_GROUPS) {
    for (const slug of group.slugs) {
      const item = bySlug.get(slug);
      if (item && !seen.has(slug)) {
        ordered.push(item);
        seen.add(slug);
      }
    }
  }
  for (const item of list) {
    if (!seen.has(item.slug)) {
      ordered.push(item);
      seen.add(item.slug);
    }
  }
  return ordered;
}

export function getDocNeighbors(
  allDocs: DocItem[],
  slug: string,
): { prevDoc: DocItem | null; nextDoc: DocItem | null } {
  const ordered = getOrderedDocs(allDocs);
  const idx = ordered.findIndex((d) => d.slug === slug);
  if (idx < 0) return { prevDoc: null, nextDoc: null };
  return {
    prevDoc: idx > 0 ? ordered[idx - 1] : null,
    nextDoc: idx + 1 < ordered.length ? ordered[idx + 1] : null,
  };
}

export function getRelatedPosts(
  allPosts: BlogItem[],
  currentSlug: string,
  tags: string[],
  limit = 3,
): BlogItem[] {
  const tagSet = new Set(tags);
  return allPosts
    .filter((p) => p.slug !== currentSlug)
    .map((post) => {
      const overlap = post.tags.reduce((acc, t) => acc + (tagSet.has(t) ? 1 : 0), 0);
      return { post, overlap };
    })
    .sort((a, b) => b.overlap - a.overlap || b.post.date.localeCompare(a.post.date))
    .slice(0, limit)
    .map((entry) => entry.post);
}
