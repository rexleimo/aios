'use client';

import { Badge } from 'wild-ui';
import { HOME_COPY } from '../../lib/home-copy';
import { UI_STRINGS } from '../../lib/site-config';
import type { BlogSummary, Locale } from '../../lib/site-types';
import { SiteHeader } from '../chrome/site-header';
import { SiteFooter } from '../chrome/site-footer';
import { HeroSection } from './hero-section';
import { ConsoleShowcase } from './console-showcase';
import { WorkflowSwitcher } from './workflow-switcher';
import { InstallSection } from './install-section';

export function HomePageView({
  locale,
  version,
  latestPosts,
}: {
  locale: Locale;
  version: string;
  latestPosts: BlogSummary[];
}) {
  const copy = HOME_COPY[locale];
  const t = UI_STRINGS[locale];

  return (
    <>
      <SiteHeader locale={locale} version={version} />
      <main>
        <HeroSection locale={locale} version={version} copy={copy} />
        <ConsoleShowcase
          eyebrow={copy.consoleEyebrow}
          title={copy.consoleTitle}
          desc={copy.consoleDesc}
          tabs={copy.consoleTabs}
        />
        <WorkflowSwitcher
          eyebrow={copy.workflowEyebrow}
          title={copy.workflowTitle}
          desc={copy.workflowDesc}
          modes={copy.workflowModes}
        />
        <section className="wild-section">
          <div className="wild-container">
            <p className="wild-eyebrow text-center">{copy.capabilitiesEyebrow}</p>
            <h2 className="wild-h2 mt-3 mb-12 text-center">{copy.capabilitiesTitle}</h2>
            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {copy.capabilities.map((cap, i) => (
                <div
                  key={cap.title}
                  className="flex h-full flex-col gap-3 border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-6 shadow-[var(--rw-card-shadow)]"
                >
                  <div>
                    <Badge tone="neutral">{`0${i + 1}`}</Badge>
                  </div>
                  <h3 className="wild-h3">{cap.title}</h3>
                  <p className="text-sm leading-relaxed text-[var(--rw-muted)]">{cap.desc}</p>
                </div>
              ))}
            </div>
          </div>
        </section>
        <InstallSection
          locale={locale}
          copy={copy}
          latestPosts={latestPosts}
          copyLabel={t.copy}
          copiedLabel={t.copied}
          minReadLabel={t.minRead}
        />
      </main>
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
