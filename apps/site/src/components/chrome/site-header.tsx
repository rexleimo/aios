"use client";

import { useState } from "react";
import { ArrowUpRight, Menu, Github } from "lucide-react";
import { Badge, Drawer, IconButton } from "wild-ui";
import { AiosLogo } from "./aios-logo";
import { LangSwitcher } from "./lang-switcher";
import { SearchDialog } from "./search-dialog";
import { UI_STRINGS, localeHref } from "../../lib/site-config";
import type { Locale } from "../../lib/site-types";

function resolveActiveKey(suffix: string): "home" | "docs" | "blog" | "pro" | null {
  const clean = suffix.replace(/^\/+|\/+$/g, "");
  if (clean === "") return "home";
  if (clean === "docs" || clean.startsWith("docs/")) return "docs";
  if (clean === "blog" || clean.startsWith("blog/")) return "blog";
  if (clean === "pro" || clean.startsWith("pro/")) return "pro";
  return null;
}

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
  const activeKey = resolveActiveKey(suffix);

  const navLinks = [
    { key: "home" as const, label: t.home, href: localeHref(locale), external: false },
    { key: "docs" as const, label: t.docs, href: localeHref(locale, "docs"), external: false },
    { key: "blog" as const, label: t.blog, href: localeHref(locale, "blog"), external: false },
    { key: "pro" as const, label: t.pro, href: localeHref(locale, "pro"), external: false },
    { key: "releases" as const, label: t.releases, href: "https://github.com/rexleimo/aios/releases", external: true },
  ];

  return (
    <>
      <header className="sticky top-0 z-40 border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <div className="wild-container flex min-h-16 items-center justify-between gap-2 py-2.5 sm:gap-4">
          <a
            href={localeHref(locale)}
            className="flex shrink-0 items-center gap-2 text-lg font-extrabold tracking-tight text-[var(--rw-strong)] sm:gap-2.5"
          >
            <AiosLogo size={28} />
            <span>AIOS</span>
            <Badge tone="neutral" className="hidden sm:inline-flex">v{version}</Badge>
          </a>

          <nav aria-label="Primary" className="hidden md:flex items-center gap-3">
            {navLinks.map((link) => {
              const isActive = activeKey === link.key;
              return (
                <a
                  key={link.key}
                  href={link.href}
                  aria-current={isActive ? "page" : undefined}
                  target={link.external ? "_blank" : undefined}
                  rel={link.external ? "noreferrer" : undefined}
                  className="wild-nav-link"
                >
                  <span>{link.label}</span>
                  {link.external ? <ArrowUpRight className="h-3.5 w-3.5 opacity-70" /> : null}
                </a>
              );
            })}
          </nav>

          <div className="wild-toolbar shrink-0">
            <SearchDialog locale={locale} />
            <LangSwitcher
              locale={locale}
              suffix={suffix}
              availableLocales={availableLocales}
            />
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
            <Drawer.Title>AIOS</Drawer.Title>
          </Drawer.Header>
          <Drawer.Body>
            <nav className="flex flex-col gap-2">
              {navLinks.map((link) => {
                const isActive = activeKey === link.key;
                return (
                  <a
                    key={link.key}
                    href={link.href}
                    aria-current={isActive ? "page" : undefined}
                    target={link.external ? "_blank" : undefined}
                    rel={link.external ? "noreferrer" : undefined}
                    onClick={() => setOpen(false)}
                    className={`flex items-center justify-between border-2 px-3 py-2 font-mono text-sm ${
                      isActive
                        ? "border-[var(--rw-strong)] bg-[var(--rw-selection)] font-bold text-[var(--rw-strong)]"
                        : "border-transparent text-[var(--rw-ink)] hover:border-[var(--rw-grid)] hover:bg-[var(--rw-selection)]"
                    }`}
                  >
                    <span>{link.label}</span>
                    {link.external ? <ArrowUpRight className="h-3.5 w-3.5 opacity-70" /> : null}
                  </a>
                );
              })}
            </nav>
          </Drawer.Body>
        </Drawer.Content>
      </Drawer.Root>
    </>
  );
}
