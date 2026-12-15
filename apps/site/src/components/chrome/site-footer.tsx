import { Badge } from "wild-ui";
import { UI_STRINGS, localeHref } from "../../lib/site-config";
import type { Locale } from "../../lib/site-types";

export function SiteFooter({ locale, version }: { locale: Locale; version: string }) {
  const t = UI_STRINGS[locale];

  return (
    <footer className="border-t-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] mt-16">
      <div className="mx-auto max-w-6xl px-4 py-8 flex flex-col items-center gap-4 sm:flex-row sm:justify-between">
        <div className="flex items-center gap-3">
          <img src="/assets/media/aios/mark.png" alt="AIOS" className="h-8 w-8" />
          <Badge tone="info">v{version} · {t.localFirstBadge}</Badge>
        </div>

        <nav className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
          <a href={localeHref(locale)}>{t.home}</a>
          <a href={localeHref(locale, "docs")}>{t.docs}</a>
          <a href={localeHref(locale, "blog")}>{t.blog}</a>
          <a href="https://github.com/rexleimo/aios/releases">{t.releases}</a>
          <a href="/llms.txt">{t.llmsTxt}</a>
          <a href="/sitemap.xml">{t.sitemap}</a>
        </nav>

        <p className="text-xs text-[var(--rw-muted)]">
          MIT License · RexAI Team
        </p>
      </div>
    </footer>
  );
}
