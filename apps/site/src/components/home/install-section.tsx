'use client';
import { useState } from 'react';
import { Check, Copy, ArrowRight, Terminal } from 'lucide-react';
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from 'wild-ui';
import { INSTALL_COMMANDS } from '../../lib/home-copy';
import { localeHref } from '../../lib/site-config';
import type { BlogSummary, HomeLocaleCopy, Locale } from '../../lib/site-types';

const CLI_SNIPPET = ['aios init --all', 'aios doctor', 'aios memo search "workflow"', 'aios team dispatch --dry-run'] as const;

export function InstallSection({ locale, copy, latestPosts, copyLabel, copiedLabel, minReadLabel }: { locale: Locale; copy: HomeLocaleCopy; latestPosts: BlogSummary[]; copyLabel: string; copiedLabel: string; minReadLabel: string }) {
  const [tab, setTab] = useState<'unix' | 'windows'>('unix');
  const [copied, setCopied] = useState(false);

  const handleCopy = async () => {
    await navigator.clipboard.writeText(INSTALL_COMMANDS[tab]);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <section className="grid gap-8 lg:grid-cols-2">
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-[--rw-strong]">
            <Terminal className="size-5" />
            {copy.installTitle}
          </CardTitle>
          <CardDescription className="text-[--rw-muted]">{copy.installDesc}</CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <Segmented
            label="OS"
            options={[{ value: 'unix', label: 'macOS / Linux' }, { value: 'windows', label: 'Windows' }]}
            value={tab}
            onValueChange={(v) => setTab(v as 'unix' | 'windows')}
          />
          <div className="relative rounded-lg bg-[--rw-recessed] p-4">
            <pre className="overflow-x-auto text-sm text-[--rw-ink]">{INSTALL_COMMANDS[tab]}</pre>
            <Button size="sm" variant="ghost" className="absolute top-2 right-2" onClick={handleCopy}>
              {copied ? <Check className="size-4 text-green-500" /> : <Copy className="size-4" />}
              <span className="sr-only">{copied ? copiedLabel : copyLabel}</span>
            </Button>
          </div>
          <ul className="space-y-1">
            {CLI_SNIPPET.map((cmd) => (
              <li key={cmd} className="rounded bg-[--rw-surface] px-3 py-1.5 font-mono text-xs text-[--rw-muted]">
                $ {cmd}
              </li>
            ))}
          </ul>
        </CardContent>
      </Card>

      <div className="space-y-4">
        <h3 className="text-lg font-semibold text-[--rw-strong]">{copy.latestPostsTitle}</h3>
        {latestPosts.map((post) => (
          <a key={post.slug} href={localeHref(locale, `/blog/${post.slug}`)} className="block">
            <Card className="transition-shadow hover:shadow-md">
              <CardContent className="flex flex-col gap-2 p-4">
                <div className="flex items-center gap-2">
                  <Badge tone="danger">{post.category}</Badge>
                  <span className="text-xs text-[--rw-muted]">{post.date}</span>
                </div>
                <p className="font-medium text-[--rw-strong]">{post.title}</p>
                <p className="text-sm text-[--rw-muted]">{post.description}</p>
                <span className="flex items-center gap-1 text-xs text-[--rw-accent]">
                  {post.readMinutes} {minReadLabel}
                  <ArrowRight className="size-3" />
                </span>
              </CardContent>
            </Card>
          </a>
        ))}
      </div>
    </section>
  );
}
