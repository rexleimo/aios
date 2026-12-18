import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const SITE_URL = 'https://cli.rexai.top';
const LOCALES = ['en', 'zh', 'ja', 'ko'];

const siteRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repoRoot = path.resolve(siteRoot, '..', '..');
const publicDir = path.join(siteRoot, 'public');

fs.rmSync(publicDir, { recursive: true, force: true });
fs.mkdirSync(publicDir, { recursive: true });

function copyDir(src, dest) {
  if (!fs.existsSync(src)) return;
  fs.mkdirSync(dest, { recursive: true });
  for (const entry of fs.readdirSync(src, { withFileTypes: true })) {
    const srcPath = path.join(src, entry.name);
    const destPath = path.join(dest, entry.name);
    if (entry.isDirectory()) {
      copyDir(srcPath, destPath);
    } else {
      fs.copyFileSync(srcPath, destPath);
    }
  }
}

copyDir(path.join(repoRoot, 'landing', 'assets', 'media'), path.join(publicDir, 'assets', 'media'));
copyDir(path.join(repoRoot, 'docs-site', 'assets'), path.join(publicDir, 'assets', 'docs'));
copyDir(path.join(repoRoot, 'blog-site', 'assets'), path.join(publicDir, 'assets', 'blog'));

const AIOS_MARK_SVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 36 36" role="img" aria-label="AIOS">
  <rect width="36" height="36" fill="#111111"/>
  <path d="M9.5 27.5 18 9l8.5 18.5" fill="none" stroke="#ffffff" stroke-width="2.8" stroke-linecap="square" stroke-linejoin="miter"/>
  <path d="M13 21.5h10" fill="none" stroke="#ffffff" stroke-width="2.8" stroke-linecap="square"/>
  <rect x="16" y="6.5" width="4" height="4" fill="#ffd43b"/>
</svg>
`;
fs.mkdirSync(path.join(publicDir, 'assets', 'media', 'aios'), { recursive: true });
fs.writeFileSync(path.join(publicDir, 'assets', 'media', 'aios', 'mark.svg'), AIOS_MARK_SVG, 'utf8');

for (const rootFile of ['llms.txt', 'llms-full.txt', 'robots.txt', '8f42c1d7b9e356a0c4d2f8b1e6a9503c.txt']) {
  const src = path.join(repoRoot, 'docs-site', rootFile);
  if (fs.existsSync(src)) {
    fs.copyFileSync(src, path.join(publicDir, rootFile));
  }
}

function readTopLevelMd(folder, { skipIndex = false } = {}) {
  if (!fs.existsSync(folder)) return [];
  const items = [];
  for (const entry of fs.readdirSync(folder, { withFileTypes: true })) {
    if (!entry.isFile() || !entry.name.endsWith('.md')) continue;
    if (skipIndex && entry.name === 'index.md') continue;
    const raw = fs.readFileSync(path.join(folder, entry.name), 'utf8').replace(/\r\n/g, '\n');
    const fmMatch = raw.match(/^---\n([\s\S]*?)\n---\n?/);
    const fm = fmMatch ? fmMatch[1] : '';
    const title = fm.match(/^title:\s*"?([^"\n]+)"?/m)?.[1]?.trim() || entry.name.replace(/\.md$/, '');
    const description = fm.match(/^description:\s*"?([^"\n]+)"?/m)?.[1]?.trim() || '';
    const date = fm.match(/^date:\s*(\d{4}-\d{2}-\d{2})/m)?.[1]?.trim() || '';
    const body = (fmMatch ? raw.slice(fmMatch[0].length) : raw)
      .replace(/```[\s\S]*?```/g, ' ')
      .replace(/[#>*`[\]()!_-]/g, ' ')
      .replace(/\s+/g, ' ')
      .trim()
      .slice(0, 220);
    items.push({ slug: entry.name.slice(0, -3), title, description, date, snippet: body });
  }
  return items.sort((a, b) => a.slug.localeCompare(b.slug));
}

function localePath(locale, suffix = '') {
  const clean = suffix.replace(/^\/+|\/+$/g, '');
  const prefix = locale === 'en' ? '' : `/${locale}`;
  return clean ? `${prefix}/${clean}/` : (prefix ? `${prefix}/` : '/');
}

const docsByLocale = {};
const blogsByLocale = {};
for (const locale of LOCALES) {
  const docDir = locale === 'en' ? path.join(repoRoot, 'docs-site') : path.join(repoRoot, 'docs-site', locale);
  const blogDir = locale === 'en' ? path.join(repoRoot, 'blog-site') : path.join(repoRoot, 'blog-site', locale);
  docsByLocale[locale] = readTopLevelMd(docDir, { skipIndex: false });
  blogsByLocale[locale] = readTopLevelMd(blogDir, { skipIndex: true });

  const searchEntries = [
    ...docsByLocale[locale].map((d) => ({
      kind: 'doc',
      slug: d.slug,
      url: localePath(locale, d.slug === 'index' ? 'docs' : `docs/${d.slug}`),
      title: d.title,
      description: d.description,
      snippet: d.snippet,
    })),
    ...blogsByLocale[locale].map((b) => ({
      kind: 'blog',
      slug: b.slug,
      url: localePath(locale, `blog/${b.slug}`),
      title: b.title,
      description: b.description,
      snippet: b.snippet,
    })),
  ];
  fs.writeFileSync(path.join(publicDir, `search-index-${locale}.json`), JSON.stringify(searchEntries));
}

function escapeXml(text) {
  return text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;');
}

const urlEntries = [];
const blogUrlEntries = [];

function addEntry(suffix, availableLocales, isBlog = false, lastmod = '') {
  for (const locale of availableLocales) {
    const loc = `${SITE_URL}${localePath(locale, suffix)}`;
    const alts = availableLocales.map(
      (altLoc) => `    <xhtml:link rel="alternate" hreflang="${altLoc}" href="${escapeXml(`${SITE_URL}${localePath(altLoc, suffix)}`)}"/>`,
    );
    const defaultLoc = availableLocales.includes('en') ? 'en' : availableLocales[0];
    alts.push(`    <xhtml:link rel="alternate" hreflang="x-default" href="${escapeXml(`${SITE_URL}${localePath(defaultLoc, suffix)}`)}"/>`);
    const lines = [
      '  <url>',
      `    <loc>${escapeXml(loc)}</loc>`,
      ...(lastmod ? [`    <lastmod>${escapeXml(lastmod)}</lastmod>`] : []),
      ...alts,
      '  </url>',
    ].join('\n');
    urlEntries.push(lines);
    if (isBlog) blogUrlEntries.push(lines);
  }
}

addEntry('', LOCALES, false);
addEntry('docs', LOCALES, false);
addEntry('blog', LOCALES, true);
addEntry('pro', LOCALES, false);

const docSlugMap = new Map();
for (const locale of LOCALES) {
  for (const d of docsByLocale[locale]) {
    if (d.slug === 'index') continue;
    if (!docSlugMap.has(d.slug)) docSlugMap.set(d.slug, []);
    docSlugMap.get(d.slug).push(locale);
  }
}
for (const [slug, locs] of docSlugMap) {
  addEntry(`docs/${slug}`, locs, false);
}

const blogSlugMap = new Map();
for (const locale of LOCALES) {
  for (const b of blogsByLocale[locale]) {
    if (!blogSlugMap.has(b.slug)) blogSlugMap.set(b.slug, { locs: [], date: b.date });
    blogSlugMap.get(b.slug).locs.push(locale);
    if (!blogSlugMap.get(b.slug).date && b.date) blogSlugMap.get(b.slug).date = b.date;
  }
}
for (const [slug, meta] of blogSlugMap) {
  addEntry(`blog/${slug}`, meta.locs, true, meta.date);
}

const wrapSitemap = (items) =>
  `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">\n${items.join('\n')}\n</urlset>\n`;

fs.writeFileSync(path.join(publicDir, 'sitemap.xml'), wrapSitemap(urlEntries), 'utf8');
fs.mkdirSync(path.join(publicDir, 'blog'), { recursive: true });
fs.writeFileSync(path.join(publicDir, 'blog', 'sitemap.xml'), wrapSitemap(blogUrlEntries), 'utf8');
fs.writeFileSync(path.join(publicDir, '.nojekyll'), '', 'utf8');

console.log(
  `[prepare-assets] public ready: ${urlEntries.length} total sitemap URLs (${blogUrlEntries.length} blog URLs), 4 search indexes, llms.txt + robots.txt copied`,
);
