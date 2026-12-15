'use client';

import { Card, CardHeader, CardTitle, CardDescription, Badge } from 'wild-ui';
import { HOME_COPY } from '../../lib/home-copy';
import { UI_STRINGS } from '../../lib/site-config';
import type { BlogSummary, Locale } from '../../lib/site-types';
import { SiteHeader } from '../chrome/site-header';
import { SiteFooter } from '../chrome/site-footer';
import { HeroSection } from './hero-section';
import { ConsoleShowcase } from './console-showcase';
import { WorkflowSwitcher } from './workflow-switcher';
import { InstallSection } from './install-section';

interface HomePageViewProps {
  locale: Locale;
  version: string;
  latestPosts: BlogSummary[];
}

export function HomePageView({ locale, version, latestPosts }: HomePageViewProps) {
  const copy = HOME_COPY[locale];
  const t = UI_STRINGS[locale];

  return (
    <>
      <SiteHeader locale={locale} version={version} />
      <main>
        <HeroSection locale={locale} version={version} copy={copy} />

        <section className="mx-auto max-w-6xl px-4 py-16">
          <p className="text-center text-sm font-semibold uppercase tracking-wide text-[var(--rw-muted)]">
            {copy.capabilitiesEyebrow}
          </p>
          <h2 className="mb-10 text-center text-3xl font-bold text-[var(--rw-ink)]">
            {copy.capabilitiesTitle}
          </h2>
          <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
            {copy.capabilities.map((cap, i) => (
              <Card
                key={i}
                className="border border-[var(--rw-outline)] bg-[var(--rw-paper)]"
              >
                <CardHeader>
                  <div className="flex items-center gap-2">
                    <Badge tone="neutral">{`0${i + 1}`}</Badge>
                  </div>
                  <CardTitle>{cap.title}</CardTitle>
                  <CardDescription>{cap.desc}</CardDescription>
                </CardHeader>
              </Card>
            ))}
          </div>
        </section>

        <ConsoleShowcase eyebrow={copy.consoleEyebrow} title={copy.consoleTitle} desc={copy.consoleDesc} tabs={copy.consoleTabs} />
        <WorkflowSwitcher eyebrow={copy.workflowEyebrow} title={copy.workflowTitle} desc={copy.workflowDesc} modes={copy.workflowModes} />
        <InstallSection locale={locale} copy={copy} latestPosts={latestPosts} copyLabel={t.copy} copiedLabel={t.copied} minReadLabel={t.minRead} />
      </main>
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
