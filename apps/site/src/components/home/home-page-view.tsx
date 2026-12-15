import { HOME_COPY } from '../../lib/home-copy';
import { UI_STRINGS } from '../../lib/site-config';
import type { BlogItem, Locale } from '../../lib/site-types';
import { SiteHeader } from '../chrome/site-header';
import { SiteFooter } from '../chrome/site-footer';
import { HeroSection } from './hero-section';
import { ConsoleShowcase } from './console-showcase';
import { WorkflowSwitcher } from './workflow-switcher';
import { InstallSection } from './install-section';

interface HomePageViewProps {
  locale: Locale;
  version: string;
  latestPosts: BlogItem[];
}

export function HomePageView({ locale, version, latestPosts }: HomePageViewProps) {
  const copy = HOME_COPY[locale];
  const t = UI_STRINGS[locale];

  return (
    <>
      <SiteHeader locale={locale} version={version} />
      <main>
        <HeroSection locale={locale} version={version} copy={copy} />

        <section className="mx-auto max-w-6xl px-4 py-14 sm:px-6 lg:px-8">
          <div className="mx-auto max-w-2xl text-center mb-10">
            <p className="text-xs font-semibold uppercase tracking-widest text-rex-blue">
              {copy.capabilitiesEyebrow}
            </p>
            <h2 className="mt-2 font-rex-display text-2xl sm:text-3xl font-bold text-rex-text">
              {copy.capabilitiesTitle}
            </h2>
          </div>

          <div className="grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {copy.capabilities.map((cap) => (
              <div
                key={cap.title}
                className="rounded-rex-md border border-rex-border bg-rex-bg-elevated p-5"
              >
                <h3 className="font-rex-display text-base font-semibold text-rex-text">
                  {cap.title}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-rex-text-muted">
                  {cap.desc}
                </p>
              </div>
            ))}
          </div>
        </section>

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
