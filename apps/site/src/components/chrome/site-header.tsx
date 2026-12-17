"use client";

import { useState } from "react";
import { Menu, Github } from "lucide-react";
import { Badge, Drawer, IconButton } from "wild-ui";
import { ThemeToggle } from "./theme-toggle";
import { LangSwitcher } from "./lang-switcher";
import { SearchDialog } from "./search-dialog";
import { UI_STRINGS, localeHref } from "../../lib/site-config";
import type { Locale } from "../../lib/site-types";

export function SiteHeader({
  locale,
  version,
  suffix = "",
  availableLocales,
}: {
  locale: Locale;
  version: string;
  suffix?: string;
  availableLocales?: readonly Locale[];
}) {
  const [open, setOpen] = useState(false);
  const t = UI_STRINGS[locale];

  const navLinks = [
    { label: t.home, href: localeHref(locale), highlight: false },
    { label: t.docs, href: localeHref(locale, "docs"), highlight: false },
    { label: t.blog, href: localeHref(locale, "blog"), highlight: false },
    { label: t.pro, href: localeHref(locale, "pro"), highlight: true },
    { label: t.releases, href: "https://github.com/rexleimo/aios/releases", highlight: false },
  ];

  return (
    <>
      <header className="sticky top-0 z-40 border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <div className="wild-container flex min-h-16 items-center justify-between gap-4 py-2">
          <a
            href={localeHref(locale)}
            className="flex items-center gap-2.5 font-bold text-lg text-[var(--rw-strong)]"
          >
            <img
              src="/assets/media/aios/mark.png"
              alt="AIOS"
              className="h-7 w-7 border border-[var(--rw-strong)]"
            />
            <span>AIOS</span>
            <Badge tone="danger">v{version}</Badge>
          </a>

          <nav className="hidden md:flex items-center gap-5">
            {navLinks.map((link) => (
              <a
                key={link.label}
                href={link.href}
                className={
                  link.highlight
                    ? "border-2 border-[var(--rw-strong)] bg-[var(--rw-accent)] px-2.5 py-0.5 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-on-accent)] shadow-[2px_2px_0_var(--rw-strong)] hover:bg-[var(--rw-selection)]"
                    : "px-1.5 py-0.5 font-mono text-xs uppercase tracking-wider text-[var(--rw-ink)] hover:bg-[var(--rw-selection)] hover:text-[var(--rw-selection-ink)]"
                }
              >
                {link.label}
              </a>
            ))}
          </nav>

          <div className="wild-toolbar">
            <SearchDialog locale={locale} />
            <LangSwitcher
              locale={locale}
              suffix={suffix}
              availableLocales={availableLocales}
            />
            <ThemeToggle locale={locale} />
            <IconButton
              variant="outline"
              size="icon"
              aria-label="GitHub"
              render={
                <a
                  href="https://github.com/rexleimo/aios"
                  target="_blank"
                  rel="noreferrer"
                />
              }
            >
              <Github className="h-4 w-4" />
            </IconButton>
            <IconButton
              variant="outline"
              size="icon"
              aria-label="Menu"
              className="md:hidden"
              onClick={() => setOpen(true)}
            >
              <Menu className="h-4 w-4" />
            </IconButton>
          </div>
        </div>
      </header>

      <Drawer.Root open={open} onOpenChange={setOpen}>
        <Drawer.Content>
          <Drawer.Header>
            <Drawer.Title>{t.docs}</Drawer.Title>
          </Drawer.Header>
          <Drawer.Body>
            <nav className="flex flex-col gap-3">
              {navLinks.map((link) => (
                <a
                  key={link.label}
                  href={link.href}
                  onClick={() => setOpen(false)}
                  className={
                    link.highlight
                      ? "inline-flex w-fit border-2 border-[var(--rw-strong)] bg-[var(--rw-accent)] px-3 py-1 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-on-accent)] shadow-[2px_2px_0_var(--rw-strong)]"
                      : "py-1 font-mono text-sm text-[var(--rw-ink)] hover:bg-[var(--rw-selection)]"
                  }
                >
                  {link.label}
                </a>
              ))}
            </nav>
          </Drawer.Body>
        </Drawer.Content>
      </Drawer.Root>
    </>
  );
}
