import fs from 'node:fs';
import path from 'node:path';
import { parse as parseYaml } from 'yaml';
import { renderMarkdownDocument } from './markdown-render';
import { LOCALES } from './site-config';
import type { BlogItem, DocItem, Locale } from './site-types';

const docsCache = new Map<Locale, DocItem[]>();
const blogsCache = new Map<Locale, BlogItem[]>();
const localesCache = new Map<string, Locale[]>();

export function resolveRepoRoot(): string {
  const cwd = process.cwd();
  if (fs.existsSync(path.join(cwd, 'docs-site'))) return cwd;
  return path.resolve(cwd, '..', '..');
}

function splitFrontmatter(raw: string): { meta: Record<string, unknown>; body: string } {
  const normalized = raw.replace(/\r\n/g, '\n');
  const match = normalized.match(/^---\n([\s\S]*?)\n---\n?/);
  if (!match) return { meta: {}, body: normalized };
  const parsed = parseYaml(match[1]);
  const meta = parsed && typeof parsed === 'object' ? (parsed as Record<string, unknown>) : {};
  return { meta, body: normalized.slice(match[0].length) };
}

function normalizeDate(value: unknown): string {
  if (value instanceof Date && !Number.isNaN(value.getTime())) {
    return value.toISOString().slice(0, 10);
  }
  return String(value ?? '').trim().slice(0, 10);
}

function listTopLevelMd(dir: string): string[] {
  if (!fs.existsSync(dir)) return [];
  return fs
    .readdirSync(dir, { withFileTypes: true })
    .filter((entry) => entry.isFile() && entry.name.endsWith('.md'))
    .map((entry) => entry.name)
    .sort();
}

function versionTupleFromTitle(title: string): [number, number, number] {
  const match = title.match(/v(\d+)\.(\d+)(?:\.(\d+))?/);
  if (!match) return [-1, -1, -1];
  return [Number(match[1]), Number(match[2]), Number(match[3] || 0)];
}

export function readRepoVersion(): string {
  return fs.readFileSync(path.join(resolveRepoRoot(), 'VERSION'), 'utf8').trim();
}

export function getAllDocs(locale: Locale): DocItem[] {
  const cached = docsCache.get(locale);
  if (cached) return cached;

  const root = resolveRepoRoot();
  const dir = locale === 'en' ? path.join(root, 'docs-site') : path.join(root, 'docs-site', locale);
  const blogDir = locale === 'en' ? path.join(root, 'blog-site') : path.join(root, 'blog-site', locale);

  const docFiles = listTopLevelMd(dir);
  const docSlugs = new Set(docFiles.map((f) => f.slice(0, -3)));
  const blogSlugs = new Set(listTopLevelMd(blogDir).filter((f) => f !== 'index.md').map((f) => f.slice(0, -3)));

  const items: DocItem[] = docFiles.map((file) => {
    const slug = file.slice(0, -3);
    const raw = fs.readFileSync(path.join(dir, file), 'utf8');
    const { meta, body } = splitFrontmatter(raw);
    const rendered = renderMarkdownDocument(body, {
      locale,
      docSlugs,
      blogSlugs,
      section: 'docs',
    });
    return {
      slug,
      title: String(meta.title ?? slug).trim(),
      description: String(meta.description ?? '').trim(),
      html: rendered.html,
      headings: rendered.headings,
      readMinutes: rendered.readMinutes,
      plainText: rendered.plainText,
    };
  });

  docsCache.set(locale, items);
  return items;
}

export function getDocBySlug(locale: Locale, slug: string): DocItem | null {
  return getAllDocs(locale).find((doc) => doc.slug === slug) ?? null;
}

export function getAllBlogs(locale: Locale): BlogItem[] {
  const cached = blogsCache.get(locale);
  if (cached) return cached;

  const root = resolveRepoRoot();
  const dir = locale === 'en' ? path.join(root, 'blog-site') : path.join(root, 'blog-site', locale);
  const docDir = locale === 'en' ? path.join(root, 'docs-site') : path.join(root, 'docs-site', locale);

  const blogFiles = listTopLevelMd(dir).filter((f) => f !== 'index.md');
  const blogSlugs = new Set(blogFiles.map((f) => f.slice(0, -3)));
  const docSlugs = new Set(listTopLevelMd(docDir).map((f) => f.slice(0, -3)));

  const items: BlogItem[] = blogFiles
    .map((file) => {
      const slug = file.slice(0, -3);
      const raw = fs.readFileSync(path.join(dir, file), 'utf8');
      const { meta, body } = splitFrontmatter(raw);
      const rendered = renderMarkdownDocument(body, {
        locale,
        docSlugs,
        blogSlugs,
        section: 'blog',
      });
      const date = normalizeDate(meta.date) || (slug.match(/^(\d{4}-\d{2})-/) ? `${slug.slice(0, 7)}-01` : '');
      const tags = Array.isArray(meta.tags) ? meta.tags.map((t) => String(t).trim()).filter(Boolean) : [];
      return {
        slug,
        title: String(meta.title ?? slug).trim(),
        description: String(meta.description ?? '').trim(),
        date,
        tags,
        category: tags[0] ?? 'Engineering',
        html: rendered.html,
        headings: rendered.headings,
        readMinutes: rendered.readMinutes,
        plainText: rendered.plainText,
      };
    })
    .sort((a, b) => {
      const aYm = a.slug.slice(0, 7);
      const bYm = b.slug.slice(0, 7);
      const aDated = /^\d{4}-\d{2}$/.test(aYm);
      const bDated = /^\d{4}-\d{2}$/.test(bYm);
      if (aDated !== bDated) return aDated ? -1 : 1;
      if (a.date !== b.date) return b.date.localeCompare(a.date);
      const [av0, av1, av2] = versionTupleFromTitle(a.title);
      const [bv0, bv1, bv2] = versionTupleFromTitle(b.title);
      if (av0 !== bv0) return bv0 - av0;
      if (av1 !== bv1) return bv1 - av1;
      if (av2 !== bv2) return bv2 - av2;
      return b.slug.localeCompare(a.slug);
    });

  blogsCache.set(locale, items);
  return items;
}

export function getBlogBySlug(locale: Locale, slug: string): BlogItem | null {
  return getAllBlogs(locale).find((post) => post.slug === slug) ?? null;
}

export function getAvailableLocales(section: 'docs' | 'blog', slug: string): Locale[] {
  const key = `${section}:${slug}`;
  const cached = localesCache.get(key);
  if (cached) return cached;

  const root = resolveRepoRoot();
  const base = section === 'docs' ? 'docs-site' : 'blog-site';
  const result: Locale[] = [];
  for (const loc of LOCALES) {
    const dir = loc === 'en' ? path.join(root, base) : path.join(root, base, loc);
    if (fs.existsSync(path.join(dir, `${slug}.md`))) {
      result.push(loc);
    }
  }
  localesCache.set(key, result);
  return result;
}
