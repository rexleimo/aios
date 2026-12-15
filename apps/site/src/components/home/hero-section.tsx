'use client';

import { ArrowRight, BookOpen, Terminal } from 'lucide-react';
import { Badge, Button, Card, CardContent } from 'wild-ui';
import { SUPPORTED_CLIENTS } from '../../lib/home-copy';
import { localeHref } from '../../lib/site-config';
import type { HomeLocaleCopy, Locale } from '../../lib/site-types';

export interface HeroSectionProps {
  locale: Locale;
  version: string;
  copy: HomeLocaleCopy;
}

export function HeroSection({ locale, version, copy }: HeroSectionProps) {
  return (
    <section className="border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
      <div className="mx-auto grid max-w-7xl gap-10 px-6 py-16 lg:grid-cols-2 lg:items-center lg:py-24">
        <div className="flex flex-col gap-6">
          <div className="flex items-center gap-3">
            <Badge tone="danger">v{version}</Badge>
            <span className="text-sm font-medium uppercase tracking-widest text-[var(--rw-muted)]">
              {copy.eyebrow}
            </span>
          </div>

          <h1 className="font-serif text-5xl leading-tight tracking-tight lg:text-6xl">
            {copy.h1}
          </h1>

          <p className="max-w-xl text-lg leading-relaxed text-[var(--rw-muted)]">
            {copy.lede}
          </p>

          <div className="flex flex-wrap items-center gap-3">
            <Button render={<a href="#install" />}>
              <Terminal className="mr-2 size-4" />
              {copy.ctaInstall}
              <ArrowRight className="ml-2 size-4" />
            </Button>

            <Button
              variant="outline"
              render={<a href={localeHref(locale, 'docs')} />}
            >
              <BookOpen className="mr-2 size-4" />
              {copy.ctaDocs}
            </Button>

            <Button
              variant="ghost"
              render={<a href={localeHref(locale, 'blog')} />}
            >
              {copy.ctaBlog}
              <ArrowRight className="ml-2 size-4" />
            </Button>
          </div>
        </div>

        <Card
          density="flush"
          className="overflow-hidden border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]"
        >
          <div className="flex items-center justify-between border-b-2 border-[var(--rw-grid)] bg-[var(--rw-recessed)] px-4 py-2 font-mono text-xs">
            <span>AIOS CONSOLE</span>
            <Badge tone="success">v{version}</Badge>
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

      <div className="mx-auto max-w-7xl px-6 pb-10">
        <p className="mb-3 text-xs font-medium uppercase tracking-widest text-[var(--rw-muted)]">
          {copy.clientsLabel}
        </p>
        <div className="flex flex-wrap gap-4">
          {SUPPORTED_CLIENTS.map((client) => (
            <span key={client.code} className="flex items-center gap-2 text-sm">
              <img src={client.icon} alt={client.name} className="size-5" />
              {client.name}
            </span>
          ))}
        </div>
      </div>
    </section>
  );
}
