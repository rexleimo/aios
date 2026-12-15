import { fileURLToPath } from "url";
import path from "path";
import fs from "fs";

const outDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..", "out");

const REQUIRED_FILES = [
  "index.html","zh/index.html","ja/index.html","ko/index.html",
  "getting-started/index.html","docs/index.html","zh/docs/index.html",
  "ja/docs/index.html","ko/docs/index.html","blog/index.html",
  "zh/blog/index.html","ja/blog/index.html","ko/blog/index.html",
  "blog/2026-12-subtraction-and-blind-benchmark/index.html",
  "zh/blog/2026-12-subtraction-and-blind-benchmark/index.html",
  "ja/blog/2026-12-subtraction-and-blind-benchmark/index.html",
  "ko/blog/2026-12-subtraction-and-blind-benchmark/index.html",
  "llms.txt","llms-full.txt","robots.txt","sitemap.xml","blog/sitemap.xml",
  "8f42c1d7b9e356a0c4d2f8b1e6a9503c.txt",
  "search-index-en.json","search-index-zh.json","search-index-ja.json","search-index-ko.json"
];

for (const f of REQUIRED_FILES) {
  const p = path.join(outDir, f);
  if (!fs.existsSync(p)) throw new Error(`Missing: ${f}`);
}

const zhBlog = fs.readFileSync(path.join(outDir, "zh/blog/2026-12-subtraction-and-blind-benchmark/index.html"), "utf8");
for (const [label, re] of [
  ['lang="zh"', /lang="zh"/],
  ['canonical', /<link[^>]+rel="canonical"[^>]*href=/i],
  ['hreflang="en"', /hreflang="en"/i],
  ['meta description', /<meta[^>]+name="description"[^>]+content=/i],
  ['application/ld+json', /"application\/ld\+json"/],
  ['data-rw-wildness="wild"', /data-rw-wildness="wild"/],
  ['data-rw-theme', /data-rw-theme/]
]) {
  if (!re.test(zhBlog)) throw new Error(`zh blog missing: ${label}`);
}

const enBlog = fs.readFileSync(path.join(outDir, "blog/2026-12-subtraction-and-blind-benchmark/index.html"), "utf8");
if (!/lang="en"/.test(enBlog)) throw new Error("en blog missing lang=\"en\"");
if (/全部文章|上一篇|下一篇/.test(enBlog)) throw new Error("en blog contains forbidden Chinese nav text");

const blogStat = fs.statSync(path.join(outDir, "blog/index.html"));
if (blogStat.size >= 350000) throw new Error(`blog/index.html too large: ${blogStat.size}`);

function collectCss(dir) {
  let result = "";
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    const full = path.join(dir, entry.name);
    if (entry.isDirectory()) result += collectCss(full);
    else if (entry.name.endsWith(".css")) result += fs.readFileSync(full, "utf8");
  }
  return result;
}

const cssAll = collectCss(path.join(outDir, "_next/static"));
for (const token of ["--rw-canvas", "--rw-accent", "rw-card"]) {
  if (!cssAll.includes(token)) throw new Error(`CSS missing: ${token}`);
}

const sitemap = fs.readFileSync(path.join(outDir, "sitemap.xml"), "utf8");
if (!sitemap.includes("zh/blog/2026-12-subtraction-and-blind-benchmark/")) throw new Error("sitemap missing zh blog URL");
if (!sitemap.includes("xhtml:link")) throw new Error("sitemap missing xhtml:link");

console.log(`✅ All checks passed`);
console.log(`   blog/index.html size: ${blogStat.size} bytes`);
console.log(`   Required files verified: ${REQUIRED_FILES.length}`);
