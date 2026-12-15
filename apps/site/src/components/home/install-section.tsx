"use client";

import { useState } from "react";
import { Check, Copy, ArrowRight, Terminal } from "lucide-react";
import { Badge, Button, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from "wild-ui";
import { INSTALL_COMMANDS } from "../../lib/home-copy";
import { localeHref } from "../../lib/site-config";
import type { BlogSummary, HomeLocaleCopy, Locale } from "../../lib/site-types";

const CLI_SNIPPET = [
  "aios init --all",
  "aios doctor",
  'aios memo search "workflow"',
  "aios team dispatch --dry-run",
] as const;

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

  const handleCopy = () => {
    navigator.clipboard.writeText(CLI_SNIPPET.join("\n"));
    setCopied(true);
    setTimeout(() => setCopied(false), 2000);
  };

  return (
    <section id="install" className="wild-section border-b-0">
      <div className="wild-container grid gap-8 lg:grid-cols-2 items-start">
        <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
          <CardHeader>
            <p className="wild-eyebrow">{copy.installEyebrow}</p>
            <CardTitle as="h2" className="wild-h2">
              {copy.installTitle}
            </CardTitle>
            <CardDescription>{copy.installDesc}</CardDescription>
          </CardHeader>
          <CardContent>
            <Segmented
              value={os}
              label="OS" onValueChange={(v: string) => setOs(v as "unix" | "windows")}
              options={[
                { value: "unix", label: "Unix / macOS" },
                { value: "windows", label: "Windows" },
              ]}
            />
            <div className="mt-4 relative">
              <pre className="bg-[var(--rw-recessed)] border border-[var(--rw-outline)] p-4 rounded-lg text-sm overflow-x-auto font-mono leading-relaxed">
                {CLI_SNIPPET.map((cmd) => (
                  <div key={cmd} className="flex items-center gap-2">
                    <Terminal size={14} className="shrink-0 opacity-50" />
                    <span>{cmd}</span>
                  </div>
                ))}
              </pre>
              <Button
                variant="primary"
                size="sm"
                onClick={handleCopy}
                className="absolute top-2 right-2"
              >
                {copied ? (
                  <>
                    <Check size={14} /> {copiedLabel}
                  </>
                ) : (
                  <>
                    <Copy size={14} /> {copyLabel}
                  </>
                )}
              </Button>
            </div>
          </CardContent>
        </Card>

        <div>
          <h3 className="wild-h2 mb-4">{copy.latestPostsTitle}</h3>
          <div className="grid gap-4">
            {latestPosts.map((post) => (
              <a
                key={post.slug}
                href={localeHref(locale, `blog/${post.slug}`)}
                className="block"
              >
                <Card className="hover:border-[var(--rw-strong)] transition-colors">
                  <CardContent className="flex items-start justify-between gap-4">
                    <div>
                      <Badge tone="danger">{post.category}</Badge>
                      <p className="mt-2 font-semibold">{post.title}</p>
                      <span className="wild-meta">
                        {post.date} · {post.readMinutes} {minReadLabel}
                      </span>
                    </div>
                    <ArrowRight size={16} className="shrink-0 mt-1 opacity-50" />
                  </CardContent>
                </Card>
              </a>
            ))}
          </div>
        </div>
      </div>
    </section>
  );
}
