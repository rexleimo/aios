"use client";

import { useState, type ReactNode } from "react";
import { Check, Copy, ArrowRight } from "lucide-react";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from "wild-ui";
import { INSTALL_COMMANDS } from "../../lib/home-copy";
import { localeHref } from "../../lib/site-config";
import type { BlogSummary, HomeLocaleCopy, Locale } from "../../lib/site-types";

const POST_INSTALL_COMMANDS = [
  "aios init --all",
  "aios doctor",
  'aios memo search "workflow"',
  "aios team dispatch --dry-run",
] as const;

function renderInlineCode(text: string): ReactNode[] {
  return text.split(/(`[^`]+`)/g).map((part, idx) => {
    if (part.startsWith("`") && part.endsWith("`") && part.length > 2) {
      return (
        <code
          key={idx}
          className="border border-[var(--rw-grid)] bg-[var(--rw-recessed)] px-1.5 py-0.5 font-mono text-[0.85em] text-[var(--rw-strong)]"
        >
          {part.slice(1, -1)}
        </code>
      );
    }
    return part;
  });
}

export function InstallSection({
  locale,
  copy,
  latestPosts,
  copyLabel,
  copiedLabel,
  minReadLabel,
}: {
  locale: Locale;
  copy: HomeLocaleCopy;
  latestPosts: BlogSummary[];
  copyLabel: string;
  copiedLabel: string;
  minReadLabel: string;
}) {
  const [os, setOs] = useState<"unix" | "windows">("unix");
  const [copied, setCopied] = useState(false);

  const installCommand = INSTALL_COMMANDS[os];
  const fullSnippet = [installCommand, ...POST_INSTALL_COMMANDS].join("\n");

  const handleCopy = () => {
    navigator.clipboard?.writeText(installCommand);
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <section id="install" className="wild-section border-b-0">
      <div className="wild-container grid gap-10 lg:grid-cols-2 items-start">
        <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-6">
          <CardHeader className="p-0 pb-5">
            <p className="wild-eyebrow">{copy.installEyebrow}</p>
            <CardTitle as="h2" className="wild-h2 mt-2">
              {copy.installTitle}
            </CardTitle>
            <CardDescription className="mt-2 leading-relaxed">{renderInlineCode(copy.installDesc)}</CardDescription>
          </CardHeader>
          <CardContent className="p-0">
            <Segmented
              value={os}
              label="OS"
              onValueChange={(v: string) => setOs(v as "unix" | "windows")}
              options={[
                { value: "unix", label: "Unix / macOS" },
                { value: "windows", label: "Windows" },
              ]}
            />
            <div className="mt-5 border-2 border-[var(--rw-strong)] bg-[var(--rw-recessed)]">
              <div className="flex items-center justify-between border-b-2 border-[var(--rw-grid)] bg-[var(--rw-surface)] px-4 py-2">
                <span className="font-mono text-xs font-bold uppercase text-[var(--rw-muted)]">
                  {os === "unix" ? "Unix / macOS Shell" : "Windows PowerShell"}
                </span>
                <Button
                  variant={copied ? "primary" : "outline"}
                  size="xs"
                  onClick={handleCopy}
                >
                  {copied ? (
                    <>
                      <Check size={13} /> {copiedLabel}
                    </>
                  ) : (
                    <>
                      <Copy size={13} /> {copyLabel}
                    </>
                  )}
                </Button>
              </div>
              <pre className="p-4 text-sm overflow-x-auto font-mono leading-relaxed text-[var(--rw-ink)]">
                <code>{fullSnippet}</code>
              </pre>
            </div>
          </CardContent>
        </Card>

        <div>
          <h3 className="wild-h2 mb-5">{copy.latestPostsTitle}</h3>
          <div className="grid gap-4">
            {latestPosts.map((post) => (
              <a
                key={post.slug}
                href={localeHref(locale, `blog/${post.slug}`)}
                className="wild-card-link p-5"
              >
                <div className="flex items-start justify-between gap-4">
                  <div className="min-w-0">
                    <Badge tone="neutral">{post.category}</Badge>
                    <p className="mt-2.5 text-base font-bold leading-snug text-[var(--rw-strong)]">
                      {post.title}
                    </p>
                    <span className="wild-meta mt-2 block">
                      {post.date} · {post.readMinutes} {minReadLabel}
                    </span>
                  </div>
                  <ArrowRight size={16} className="shrink-0 mt-1 text-[var(--rw-strong)]" />
                </div>
              </a>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
