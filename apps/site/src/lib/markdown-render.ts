import MarkdownIt from 'markdown-it';
import hljs from 'highlight.js';
import type { Locale, TocHeading } from './site-types';

export function slugifyHeading(text: string, used: Set<string>): string {
  const base =
    text
      .trim()
      .toLowerCase()
      .replace(/[^\p{L}\p{N}]+/gu, '-')
      .replace(/^-+|-+$/g, '') || 'heading';

  if (!used.has(base)) {
    used.add(base);
    return base;
  }

  let counter = 2;
  let candidate: string;
  do {
    candidate = `${base}-${counter}`;
    counter += 1;
  } while (used.has(candidate));

  used.add(candidate);
  return candidate;
}

function createMarkdownRenderer(headings: TocHeading[], usedSlugs: Set<string>): MarkdownIt {
  const md = new MarkdownIt({
    html: true,
    linkify: true,
    typographer: false,
  });

  md.options.highlight = (code: string, lang: string): string => {
    const language = (lang || '').trim().split(/\s+/)[0] || '';
    if (language && hljs.getLanguage(language)) {
      const highlighted = hljs.highlight(code, { language, ignoreIllegals: true }).value;
      const safeLang = md.utils.escapeHtml(language);
      return [
        `<div class="rex-code-block" data-lang="${safeLang}">`,
        `<div class="rex-code-head"><span>${safeLang}</span>`,
        `<button type="button" class="rex-copy-btn" data-copy-code>Copy</button></div>`,
        `<pre><code class="hljs language-${safeLang}">${highlighted}</code></pre>`,
        `</div>`,
      ].join('');
    }
    const escaped = md.utils.escapeHtml(code);
    return [
      `<div class="rex-code-block" data-lang="text">`,
      `<div class="rex-code-head"><span>code</span>`,
      `<button type="button" class="rex-copy-btn" data-copy-code>Copy</button></div>`,
      `<pre><code class="hljs">${escaped}</code></pre>`,
      `</div>`,
    ].join('');
  };

  const defaultHeadingOpen =
    md.renderer.rules.heading_open ??
    ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));

  md.renderer.rules.heading_open = (tokens, idx, options, env, self) => {
    const tag = tokens[idx].tag;
    if (tag === 'h2' || tag === 'h3') {
      let textContent = '';
      for (let i = idx + 1; i < tokens.length; i += 1) {
        if (tokens[i].type === 'heading_close') break;
        if (tokens[i].type === 'inline' && tokens[i].children) {
          for (const child of tokens[i].children ?? []) {
            if (child.type === 'text' || child.type === 'code_inline') {
              textContent += child.content;
            } else if (child.type === 'softbreak' || child.type === 'hardbreak') {
              textContent += ' ';
            }
          }
        } else if (tokens[i].type === 'text' || tokens[i].type === 'code_inline') {
          textContent += tokens[i].content;
        } else if (tokens[i].type === 'softbreak' || tokens[i].type === 'hardbreak') {
          textContent += ' ';
        }
      }
      const cleanText = textContent.trim();
      const id = slugifyHeading(cleanText, usedSlugs);
      tokens[idx].attrSet('id', id);
      headings.push({
        id,
        text: cleanText,
        level: tag === 'h2' ? 2 : 3,
      });
    }
    return defaultHeadingOpen(tokens, idx, options, env, self);
  };

  const defaultTableOpen =
    md.renderer.rules.table_open ??
    ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));
  const defaultTableClose =
    md.renderer.rules.table_close ??
    ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));

  md.renderer.rules.table_open = (tokens, idx, options, env, self) =>
    `<div class="rex-table-wrap">${defaultTableOpen(tokens, idx, options, env, self)}`;
  md.renderer.rules.table_close = (tokens, idx, options, env, self) =>
    `${defaultTableClose(tokens, idx, options, env, self)}</div>`;

  return md;
}

function preprocessMkDocsTabs(rawMarkdown: string): string {
  const lines = rawMarkdown.replace(/\r\n/g, '\n').split('\n');
  const out: string[] = [];
  let inFence = false;
  let fenceChar = '';

  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i];
    const fenceMatch = line.match(/^\s*(`{3,}|~{3,})/);
    if (fenceMatch) {
      const ch = fenceMatch[1][0];
      if (!inFence) {
        inFence = true;
        fenceChar = ch;
      } else if (ch === fenceChar) {
        inFence = false;
        fenceChar = '';
      }
      out.push(line);
      continue;
    }

    const tabMatch = !inFence ? line.match(/^===\s+"([^"]+)"\s*$/) : null;
    if (!tabMatch) {
      out.push(line);
      continue;
    }

    out.push(`**${tabMatch[1]}**`, '');
    let j = i + 1;
    while (j < lines.length) {
      const next = lines[j];
      if (next.trim() === '') {
        let lookahead = j + 1;
        while (lookahead < lines.length && lines[lookahead].trim() === '') lookahead += 1;
        if (lookahead < lines.length && /^(?: {4}|\t)/.test(lines[lookahead])) {
          out.push('');
          j += 1;
          continue;
        }
        break;
      }
      if (/^(?: {4}|\t)/.test(next)) {
        out.push(next.replace(/^(?: {4}|\t)/, ''));
        j += 1;
        continue;
      }
      break;
    }
    out.push('');
    i = j - 1;
  }

  return out.join('\n');
}

function stripLeadingH1(htmlText: string): string {
  return htmlText.replace(/^\s*<h1[^>]*>[\s\S]*?<\/h1>\s*/, '');
}

function rewriteAssetAndDocLinks(
  rawHtml: string,
  locale: Locale,
  docSlugs: Set<string>,
  blogSlugs: Set<string>,
  section: 'docs' | 'blog',
): string {
  const prefix = locale === 'en' ? '' : `/${locale}`;

  let htmlText = rawHtml.replace(/<a\s+href="([^"]*)"/g, (full, href: string) => {
    if (/^(https?:|mailto:|tel:|#)/i.test(href)) return full;
    if (href.startsWith('/')) return full;

    const mdMatch = href.match(/^([^#?]+?)\.md([#?].*)?$/);
    if (mdMatch) {
      const base = mdMatch[1].split('/').pop() ?? '';
      const suffix = mdMatch[2] ?? '';
      if (base === 'index' && section === 'docs') {
        return `<a href="${prefix}/docs/${suffix}"`;
      }
      if (docSlugs.has(base)) {
        return `<a href="${prefix}/docs/${base}/${suffix}"`;
      }
      if (blogSlugs.has(base)) {
        return `<a href="${prefix}/blog/${base}/${suffix}"`;
      }
    }
    return full;
  });

  htmlText = htmlText
    .replace(/src="(?:\.\.\/)*assets\/(visual-[^"]+)"/g, 'src="/assets/docs/$1"')
    .replace(/src="(?:\.\.\/)*assets\/([^"]+)"/g, `src="/assets/${section}/$1"`)
    .replace(/src="https:\/\/cli\.rexai\.top\/assets\/([^"]+)"/g, 'src="/assets/docs/$1"');

  return htmlText;
}

export function renderMarkdownDocument(
  rawMarkdown: string,
  opts: {
    locale: Locale;
    docSlugs: Set<string>;
    blogSlugs: Set<string>;
    section: 'docs' | 'blog';
  },
): {
  html: string;
  headings: TocHeading[];
  plainText: string;
  readMinutes: number;
} {
  const headings: TocHeading[] = [];
  const usedSlugs = new Set<string>();
  const md = createMarkdownRenderer(headings, usedSlugs);

  const rendered = md.render(preprocessMkDocsTabs(rawMarkdown));
  const withoutH1 = stripLeadingH1(rendered);
  const html = rewriteAssetAndDocLinks(withoutH1, opts.locale, opts.docSlugs, opts.blogSlugs, opts.section);

  const plainText = html
    .replace(/<div class="rex-code-head">[\s\S]*?<\/div>/g, ' ')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim();

  const cjkChars = (plainText.match(/[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7af]/g) ?? []).length;
  const latinWords = plainText
    .replace(/[\u3040-\u30ff\u3400-\u4dbf\u4e00-\u9fff\uac00-\ud7af]/g, ' ')
    .split(/\s+/)
    .filter(Boolean).length;

  const readMinutes = Math.max(1, Math.ceil(cjkChars / 320 + latinWords / 200));
  return { html, headings, plainText, readMinutes };
}
