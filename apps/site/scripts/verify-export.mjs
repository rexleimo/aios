import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const outDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', 'out');
const REQUIRED = [
  'index.html',
  'zh/index.html',
  'ja/index.html',
  'ko/index.html',
  'pro/index.html',
  'zh/pro/index.html',
  'ja/pro/index.html',
  'ko/pro/index.html',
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
  'assets/media/aios/mark.svg',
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
const read = (f) => fs.readFileSync(path.join(outDir, f), 'utf8');
const has = (s, ...v) => v.forEach((x) => assert.ok(x instanceof RegExp ? x.test(s) : s.includes(x), `Missing ${x}`));
const notHas = (s, re) => assert.ok(!re.test(s), `Unexpected ${re}`);

for (const f of REQUIRED) assert.ok(fs.existsSync(path.join(outDir, f)), `Missing file: ${f}`);

const idx = read('index.html'), zhIdx = read('zh/index.html');
has(idx, 'href="/pro/"', 'data-rw-recipe="product"', 'data-rw-theme="light"', '/assets/media/aios/mark.svg');
has(zhIdx, 'href="/zh/pro/"', 'data-rw-recipe="product"', 'data-rw-theme="light"', '/assets/media/aios/mark.svg');
for (const s of [idx, zhIdx]) {
  has(s, '/assets/media/aios/live-home.png', 'wild-client-icon-plate', 'Hermes', 'WorkBuddy', 'Qoder', 'id="install"', 'wild-container', 'wild-toolbar');
  notHas(s, /<img[^>]+src=""/);
  notHas(s, /Dark mode|深色模式|ダーク|다크|mark\.png/);
}

for (const proPage of [read('pro/index.html'), read('zh/pro/index.html')]) {
  has(proPage, 'https://aios-pro.rexai.top', 'data-rw-recipe="product"', 'data-rw-wildness="wild"');
}

const zhBlog = read('zh/blog/index.html');
has(zhBlog, 'href="/zh/docs/"', 'href="/zh/blog/2026-12-subtraction-and-blind-benchmark/"', 'href="https://github.com/rexleimo/aios/releases"', /\d+\s*分钟阅读/);
const zhBlogPostLinks = new Set([...zhBlog.matchAll(/href="(\/zh\/blog\/[^"/]+\/)"/g)].map((m) => m[1]));
assert.ok(zhBlogPostLinks.size >= 50, `Expected clickable links for every blog post, got ${zhBlogPostLinks.size}`);
notHas(zhBlog, /wild-link/);

const zhDocs = read('zh/docs/index.html');
has(zhDocs, /\d+\s*分钟阅读/, 'wild-card-link', 'wild-section-num');
notHas(zhDocs, /text-muted-foreground|bg-primary|text-primary/);

const zhWhy = read('zh/docs/why-agents-forget-context/index.html');
has(zhWhy, '<h1', 'wild-article', 'wild-toolbar', 'data-rw-wildness="wild"', 'rex-code-block', 'rex-copy-btn', 'wild-prose', /\d+\s*分钟阅读/);
notHas(zhWhy, /bg-background|bg-paper|wild-link|>Soft<|>Std<|href="#heading"/);

const enStart = read('docs/getting-started/index.html');
notHas(enStart, /===\s*&quot;macOS \/ Linux&quot;|href="#heading"/);

const zhBench = read('zh/blog/2026-12-subtraction-and-blind-benchmark/index.html');
has(zhBench, 'lang="zh"', /canonical/i, /hreflang="en"/i, /meta[^>]+description/i, /application\/ld\+json/);
notHas(zhBench, /zh\/home/);

const tempBlog = read('blog/2026-10-v680-test-runner-owns-the-temp-directory/index.html');
has(tempBlog, 'rex-table-wrap');

assert.ok(fs.statSync(path.join(outDir, 'blog/index.html')).size < 450000, 'blog/index.html too large');

const cssDir = path.join(outDir, '_next/static');
let cssAll = '';
if (fs.existsSync(cssDir)) {
  const walkCSS = (d) => fs.readdirSync(d).forEach((f) => {
    const fp = path.join(d, f);
    fs.statSync(fp).isDirectory() ? walkCSS(fp) : f.endsWith('.css') && (cssAll += fs.readFileSync(fp, 'utf8'));
  });
  walkCSS(cssDir);
}
has(cssAll, '.wild-container', '.wild-toolbar', '.wild-h1', '.wild-nav-link', '.wild-card-link', '--rw-canvas', '--rw-accent', 'rw-card', '.rex-code-block', '.rex-code-head', '.rex-copy-btn', '.rex-table-wrap', '.wild-prose');
notHas(cssAll, /var\(--rw-(bg|fg|on-surface)\)/);

const sitemap = read('sitemap.xml');
has(sitemap, 'zh/blog/2026-12-subtraction-and-blind-benchmark/', 'xhtml:link', 'https://cli.rexai.top/pro/', 'https://cli.rexai.top/zh/pro/');

console.log('OK');
