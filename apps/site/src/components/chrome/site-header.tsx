"use client";

import { useState } from "react";
import { Menu, Github } from "lucide-react";
import { Badge, Button, Drawer, IconButton } from "wild-ui";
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
    { label: t.home, href: localeHref(locale) },
    { label: t.docs, href: localeHref(locale, "docs") },
    { label: t.blog, href: localeHref(locale, "blog") },
    { label: t.releases, href: "https://github.com/rexleimo/aios/releases" },
  ];

  return (
    <header className="sticky top-0 z-40 border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="mx-auto flex h-16 max-w-7xl items-center justify-between px-4">
        <a href={localeHref(locale)} className="flex items-center gap-2 font-bold text-lg">
          <img src="/assets/media/aios/mark.png" alt="AIOS" className="h-8 w-8" />
          AIOS
          <Badge tone="danger">v{version}</Badge>
        </a>

        <nav className="hidden md:flex items-center gap-6">
          {navLinks.map((link) => (
            <a
              key={link.label}
              href={link.href}
              className="text-sm font-medium hover:underline"
            >
              {link.label}
            </a>
          ))}
        </nav>

        <div className="flex items-center gap-2">
          <SearchDialog locale={locale} />
          <LangSwitcher locale={locale} suffix={suffix} availableLocales={availableLocales} />
          <ThemeToggle locale={locale} />
          <IconButton
            aria-label="GitHub"
            render={
              <a href="https://github.com/rexleimo/aios" target="_blank" rel="noreferrer" />
            }
          >
            <Github size={20} />
          </IconButton>
          <IconButton aria-label="Open menu" className="md:hidden" onClick={() => setOpen(true)}>
            <Menu size={20} />
          </IconButton>
        </div>
      </div>

      <Drawer.Root open={open} onOpenChange={setOpen}>
        <Drawer.Content>
          <Drawer.Header>
            <Drawer.Title>Navigation</Drawer.Title>
          </Drawer.Header>
          <nav className="flex flex-col gap-4 p-4">
            {navLinks.map((link) => (
              <a
                key={link.label}
                href={link.href}
                className="text-base font-medium hover:underline"
                onClick={() => setOpen(false)}
              >
                {link.label}
              </a>
            ))}
          </nav>
        </Drawer.Content>
      </Drawer.Root>
    </header>
  );
}
