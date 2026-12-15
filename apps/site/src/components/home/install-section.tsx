'use client';

import { useState } from 'react';
import { Check, Copy, Terminal, ArrowRight } from 'lucide-react';
import { INSTALL_COMMANDS } from '../../lib/home-copy';
import { localeHref } from '../../lib/site-config';
import type { BlogItem, HomeLocaleCopy, Locale } from '../../lib/site-types';

interface InstallSectionProps {
  locale: Locale;
  copy: HomeLocaleCopy;
  latestPosts: BlogItem[];
  copyLabel: string;
  copiedLabel: string;
  minReadLabel: string;
}

const CLI_SNIPPET = [
  'aios init --all',
  'aios doctor',
  'aios memo search "workflow"',
  'aios team dispatch --dry-run',
];

export function InstallSection({
  locale,
  copy,
  latestPosts,
  copyLabel,
  copiedLabel,
  minReadLabel,
}: InstallSectionProps) {
  const [tab, setTab] = useState<'unix' | 'windows'>('unix');
  const [copied, setCopied] = useState(false);

  const cmd = INSTALL_COMMANDS[tab];

  const handleCopy = () => {
    navigator.clipboard?.writeText(cmd).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1600);
    });
  };

  return (
    <section id="install" className="mx-auto max-w-6xl px-4 py-16 sm:px-6 lg:px-8">
      <div className="rounded-rex-lg border border-rex-border bg-rex-panel p-6 sm:p-10">
        <div className="mx-auto max-w-2xl text-center">
          <p className="text-xs font-semibold uppercase tracking-widest text-rex-blue">
            {copy.installEyebrow}
          </p>
          <h2 className="mt-2 font-rex-display text-2xl sm:text-3xl font-bold text-rex-text">
            {copy.installTitle}
          </h2>
          <p className="mt-3 text-sm sm:text-base text-rex-text-muted">{copy.installDesc}</p>
        </div>

        <div className="mt-8 flex justify-center gap-2">
          <button
            type="button"
            onClick={() => setTab('unix')}
            className={`rounded-rex-sm border px-4 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
              tab === 'unix'
                ? 'border-rex-blue bg-rex-blue text-white'
                : 'border-rex-border bg-rex-bg-elevated text-rex-text-muted hover:text-rex-text'
            }`}
          >
            macOS / Linux
          </button>
          <button
            type="button"
            onClick={() => setTab('windows')}
            className={`rounded-rex-sm border px-4 py-1.5 text-xs font-medium transition-colors cursor-pointer ${
              tab === 'windows'
                ? 'border-rex-blue bg-rex-blue text-white'
                : 'border-rex-border bg-rex-bg-elevated text-rex-text-muted hover:text-rex-text'
            }`}
          >
            Windows PowerShell
          </button>
        </div>

        <div className="mx-auto mt-5 max-w-3xl overflow-hidden rounded-rex-md border border-rex-border bg-rex-bg-elevated">
          <div className="flex items-center justify-between border-b border-rex-border bg-rex-panel-soft px-4 py-2 text-xs text-rex-text-muted">
            <span className="inline-flex items-center gap-1.5 font-rex-mono">
              <Terminal className="h-3.5 w-3.5 text-rex-blue" />
              {tab === 'unix' ? 'bash' : 'powershell'}
            </span>
            <button
              type="button"
              onClick={handleCopy}
              className="inline-flex items-center gap-1 rounded border border-rex-border bg-rex-bg-elevated px-2 py-0.5 text-[11px] text-rex-text-muted hover:text-rex-text cursor-pointer"
            >
              {copied ? <Check className="h-3 w-3 text-rex-green" /> : <Copy className="h-3 w-3" />}
              <span>{copied ? copiedLabel : copyLabel}</span>
            </button>
          </div>
          <pre className="overflow-x-auto px-4 py-3 font-rex-mono text-xs sm:text-sm text-rex-text">
            <code>{cmd}</code>
          </pre>
          <div className="border-t border-rex-border bg-rex-panel px-4 py-3 font-rex-mono text-xs text-rex-text-muted space-y-1">
            {CLI_SNIPPET.map((line) => (
              <div key={line}>
                <span className="text-rex-blue mr-2">$</span>
                {line}
              </div>
            ))}
          </div>
        </div>
      </div>

      {latestPosts.length > 0 && (
        <div className="mt-16">
          <div className="mb-6 flex items-center justify-between">
            <h2 className="font-rex-display text-2xl font-bold text-rex-text">
              {copy.latestPostsTitle}
            </h2>
            <a
              href={localeHref(locale, 'blog')}
              className="inline-flex items-center gap-1 text-sm font-medium text-rex-blue hover:underline"
            >
              <span>{copy.ctaBlog}</span>
              <ArrowRight className="h-3.5 w-3.5" />
            </a>
          </div>
          <div className="grid gap-5 md:grid-cols-3">
            {latestPosts.map((post) => (
              <a
                key={post.slug}
                href={localeHref(locale, `blog/${post.slug}`)}
                className="group rounded-rex-md border border-rex-border bg-rex-panel p-5 transition-colors hover:border-rex-blue"
              >
                <div className="flex items-center gap-2 text-xs text-rex-text-muted">
                  {post.date && <time dateTime={post.date}>{post.date}</time>}
                  <span>·</span>
                  <span>
                    {post.readMinutes} {minReadLabel}
                  </span>
                </div>
                <h3 className="mt-2 font-rex-display text-base font-semibold text-rex-text group-hover:text-rex-blue">
                  {post.title}
                </h3>
                {post.description && (
                  <p className="mt-2 line-clamp-2 text-xs leading-relaxed text-rex-text-muted">
                    {post.description}
                  </p>
                )}
              </a>
            ))}
          </div>
        </div>
      )}
    </section>
  );
}
