import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { fileURLToPath } from 'node:url';

const outDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', 'out');
const REQUIRED = ['index.html','zh/index.html','ja/index.html','ko/index.html','getting-started/index.html','docs/index.html','zh/docs/index.html','ja/docs/index.html','ko/docs/index.html','blog/index.html','zh/blog/index.html','ja/blog/index.html','ko/blog/index.html','blog/2026-12-subtraction-and-blind-benchmark/index.html','zh/blog/2026-12-subtraction-and-blind-benchmark/index.html','ja/blog/2026-12-subtraction-and-blind-benchmark/index.html','ko/blog/2026-12-subtraction-and-blind-benchmark/index.html','llms.txt','llms-full.txt','robots.txt','sitemap.xml','blog/sitemap.xml','8f42c1d7b9e356a0c4d2f8b1e6a9503c.txt','search-index-en.json','search-index-zh.json','search-index-ja.json','search-index-ko.json'];
for (const f of REQUIRED) assert.ok(fs.existsSync(path.join(outDir, f)), `Missing: ${f}`);
const read = p => fs.readFileSync(path.join(outDir, p), 'utf8');
const has = (s, ...v) => v.forEach(x => assert.ok(s.includes(x), `Missing "${x}"`));
const notHas = (s, re) => { const m = s.match(re); assert.ok(!m, `Unexpected match: ${re}`); };
for (const f of ['zh/index.html', 'index.html']) {
  const h = read(f);
  has(h, '/assets/media/aios/live-home.png', 'wild-client-icon-plate', 'Hermes', 'WorkBuddy', 'Qoder', 'id="install"', 'wild-container', 'wild-toolbar');
  notHas(h, /<img[^>]+src=""/);
}
{
  const h = read('zh/blog/index.html');
  has(h, 'href="/zh/docs/"', 'href="/zh/blog/2026-12-subtraction-and-blind-benchmark/"', 'href="https://github.com/rexleimo/aios/releases"');
  assert.ok(/\d+\s*分钟阅读/.test(h), 'Missing reading time in zh/blog/index.html');
}
assert.ok(/\d+\s*分钟阅读/.test(read('zh/docs/index.html')), 'Missing reading time in zh/docs/index.html');
{
  const h = read('zh/docs/why-agents-forget-context/index.html');
  has(h, '<h1', 'wild-article', 'wild-toolbar', 'data-rw-wildness="wild"');
  notHas(h, /bg-background|bg-paper/);
}
{
  const h = read('zh/blog/2026-12-subtraction-and-blind-benchmark/index.html');
  assert.ok(/lang="zh"/.test(h), 'Missing lang="zh"');
  assert.ok(/canonical/i.test(h), 'Missing canonical');
  assert.ok(/hreflang="en"/i.test(h), 'Missing hreflang="en"');
  assert.ok(/meta[^>]+description/i.test(h), 'Missing meta description');
  assert.ok(/application\/ld\+json/.test(h), 'Missing ld+json');
  notHas(h, /zh\/home/);
}
assert.ok(fs.statSync(path.join(outDir, 'blog/index.html')).size < 350000, 'blog/index.html too large');
{
  const cssDir = path.join(outDir, '_next/static');
  const walkCSS = d => { for (const e of fs.readdirSync(d, { withFileTypes: true })) { const fp = path.join(d, e.name); if (e.isDirectory()) walkCSS(fp); else if (e.name.endsWith('.css')) { const c = fs.readFileSync(fp, 'utf8'); has(c, '.wild-container', '.wild-toolbar', '.wild-h1', '--rw-canvas', '--rw-accent', 'rw-card'); notHas(c, /var\(--rw-(bg|fg|on-surface)\)/); } } };
  walkCSS(cssDir);
}
{
  const sm = read('sitemap.xml');
  has(sm, 'zh/blog/2026-12-subtraction-and-blind-benchmark/', 'xhtml:link');
}
console.log('OK');
