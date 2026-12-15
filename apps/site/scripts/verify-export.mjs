import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const siteRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const outDir = path.join(siteRoot, 'out');

const REQUIRED_FILES = [
  'index.html',
  'zh/index.html',
  'ja/index.html',
  'ko/index.html',
  'getting-started/index.html',
  'docs/index.html',
  'zh/docs/index.html',
  'ja/docs/index.html',
  'ko/docs/index.html',
  'blog/index.html',
  'zh/blog/index.html',
  'ja/blog/index.html',
  'ko/blog/index.html',
  'blog/2026-12-subtraction-and-blind-benchmark/index.html',
  'zh/blog/2026-12-subtraction-and-blind-benchmark/index.html',
  'ja/blog/2026-12-subtraction-and-blind-benchmark/index.html',
  'ko/blog/2026-12-subtraction-and-blind-benchmark/index.html',
  'llms.txt',
  'llms-full.txt',
  'robots.txt',
  'sitemap.xml',
  'blog/sitemap.xml',
  '8f42c1d7b9e356a0c4d2f8b1e6a9503c.txt',
  'search-index-en.json',
  'search-index-zh.json',
  'search-index-ja.json',
  'search-index-ko.json',
];

for (const rel of REQUIRED_FILES) {
  const full = path.join(outDir, rel);
  assert.ok(fs.existsSync(full), `Missing exported file: ${rel}`);
}

const zhBlog = fs.readFileSync(path.join(outDir, 'zh/blog/2026-12-subtraction-and-blind-benchmark/index.html'), 'utf8');
assert.match(zhBlog, /<html[^>]+\blang="zh"/);
assert.match(zhBlog, /<link[^>]+rel="canonical"[^>]+href="https:\/\/cli\.rexai\.top\/zh\/blog\/2026-12-subtraction-and-blind-benchmark\/"/);
assert.match(zhBlog, /hrefLang="en"|hreflang="en"/);
assert.match(zhBlog, /<meta[^>]+name="description"/);
assert.match(zhBlog, /application\/ld\+json/);

const enBlog = fs.readFileSync(path.join(outDir, 'blog/2026-12-subtraction-and-blind-benchmark/index.html'), 'utf8');
assert.match(enBlog, /<html[^>]+\blang="en"/);
assert.doesNotMatch(enBlog, /全部文章|上一篇|下一篇/);

const sitemap = fs.readFileSync(path.join(outDir, 'sitemap.xml'), 'utf8');
assert.match(sitemap, /https:\/\/cli\.rexai\.top\/zh\/blog\/2026-12-subtraction-and-blind-benchmark\//);
assert.match(sitemap, /xhtml:link/);

console.log(`[verify-export] OK: verified ${REQUIRED_FILES.length} required artifacts and SEO/i18n checks in ${outDir}`);
