"use client";

import { ArrowRight, ArrowUpRight, BookOpen, Terminal } from "lucide-react";
import { Badge, Button, Card, CardContent } from "wild-ui";
import { SUPPORTED_CLIENTS } from "../../lib/home-copy";
import { UI_STRINGS, localeHref } from "../../lib/site-config";
import type { HomeLocaleCopy, Locale } from "../../lib/site-types";

export interface HeroSectionProps {
  locale: Locale;
  version: string;
  copy: HomeLocaleCopy;
}

export function HeroSection({ locale, version, copy }: HeroSectionProps) {
  const ui = UI_STRINGS[locale];
  return (
    <section className="border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="wild-container py-16 lg:py-24">
        <div className="grid gap-12 lg:grid-cols-2 lg:items-center">
          <div>
            <div className="flex flex-wrap items-center gap-3">
              <Badge tone="neutral">v{version}</Badge>
              <span className="wild-eyebrow">{copy.eyebrow}</span>
            </div>
            <h1 className="wild-h1 mt-5">{copy.h1}</h1>
            <p className="wild-lede mt-5">{copy.lede}</p>
            <div className="mt-8 flex flex-wrap items-center gap-3">
              <Button variant="primary" size="md" render={<a href="#install" />}>
                {copy.ctaInstall}
                <ArrowRight className="h-4 w-4 shrink-0" />
              </Button>
              <Button
                variant="outline"
                size="md"
                render={<a href={localeHref(locale, "docs")} />}
              >
                <BookOpen className="h-4 w-4 shrink-0" />
                {copy.ctaDocs}
              </Button>
              <Button
                variant="outline"
                size="md"
                render={<a href={localeHref(locale, "pro")} />}
              >
                {ui.pro}
                <ArrowUpRight className="h-4 w-4 shrink-0" />
              </Button>
            </div>
          </div>

          <Card
            density="flush"
            className="overflow-hidden border-2 border-[var(--rw-strong)] bg-[var(--rw-surface)]"
          >
            <div className="flex items-center gap-2 border-b-2 border-[var(--rw-strong)] bg-[var(--rw-recessed)] px-4 py-3">
              <Terminal className="h-4 w-4 text-[var(--rw-strong)]" />
              <span className="font-mono text-xs font-bold text-[var(--rw-strong)]">
                {copy.consoleTitle}
              </span>
            </div>
            <CardContent className="p-0">
              <img
                src="/assets/media/aios/live-home.png"
                alt="AIOS Console"
                className="block w-full"
              />
            </CardContent>
          </Card>
        </div>
      </div>

      <div className="wild-container pb-14">
        <p className="wild-eyebrow mb-4">{copy.clientsLabel}</p>
        <div className="flex flex-wrap gap-2.5">
          {SUPPORTED_CLIENTS.map((client) => (
            <span
              key={client.code}
              className="inline-flex items-center gap-2 border-2 border-[var(--rw-grid)] bg-[var(--rw-surface)] px-3 py-1.5 text-xs font-semibold text-[var(--rw-ink)]"
            >
              {client.icon ? (
                <span className="wild-client-icon-plate">
                  <img
                    src={client.icon}
                    alt={client.name}
                    width={16}
                    height={16}
                    className="h-4 w-4 object-contain"
                  />
                </span>
              ) : (
                <span className="inline-flex h-5 w-5 items-center justify-center border border-[var(--rw-strong)] bg-[var(--rw-recessed)] font-mono text-[10px] font-bold text-[var(--rw-strong)]">
                  {client.code}
                </span>
              )}
              <span>{client.name}</span>
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
