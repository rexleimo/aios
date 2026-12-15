import { ArrowRight, BookOpen, Terminal } from 'lucide-react';
import { SUPPORTED_CLIENTS } from '../../lib/home-copy';
import { localeHref } from '../../lib/site-config';
import type { HomeLocaleCopy, Locale } from '../../lib/site-types';

interface HeroSectionProps {
  locale: Locale;
  version: string;
  copy: HomeLocaleCopy;
}

export function HeroSection({ locale, version, copy }: HeroSectionProps) {
  return (
    <>
      <section className="mx-auto max-w-7xl px-4 pt-12 pb-16 sm:px-6 lg:px-8 lg:pt-16">
        <div className="grid items-center gap-12 lg:grid-cols-[1.05fr_0.95fr]">
          <div>
            <div className="inline-flex items-center gap-2 rounded-full border border-rex-border bg-rex-panel px-3 py-1 text-xs font-medium text-rex-text-muted">
              <span>{copy.eyebrow}</span>
              <span className="font-rex-mono font-semibold text-rex-blue">v{version}</span>
            </div>

            <h1 className="mt-5 font-rex-display text-3xl font-bold tracking-tight text-rex-text sm:text-5xl leading-[1.12]">
              {copy.h1}
            </h1>

            <p className="mt-5 max-w-xl text-base leading-relaxed text-rex-text-body sm:text-lg">
              {copy.lede}
            </p>

            <div className="mt-7 flex flex-wrap items-center gap-3">
              <a
                href="#install"
                className="inline-flex items-center gap-2 rounded-rex-md bg-rex-blue px-5 py-2.5 text-sm font-semibold text-white shadow-sm transition-opacity hover:opacity-90"
              >
                <Terminal className="h-4 w-4" aria-hidden="true" />
                <span>{copy.ctaInstall}</span>
                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </a>

              <a
                href={localeHref(locale, 'docs/getting-started')}
                className="inline-flex items-center gap-2 rounded-rex-md border border-rex-border bg-rex-panel px-5 py-2.5 text-sm font-semibold text-rex-text transition-colors hover:bg-rex-panel-soft"
              >
                <BookOpen className="h-4 w-4" aria-hidden="true" />
                <span>{copy.ctaDocs}</span>
              </a>

              <a
                href={localeHref(locale, 'blog')}
                className="inline-flex items-center gap-1.5 px-3 py-2.5 text-sm font-medium text-rex-text-muted hover:text-rex-blue transition-colors"
              >
                <span>{copy.ctaBlog}</span>
                <ArrowRight className="h-3.5 w-3.5" aria-hidden="true" />
              </a>
            </div>

            <div className="mt-8">
              <p className="mb-3 text-xs font-medium uppercase tracking-wider text-rex-text-soft">
                {copy.clientsLabel}
              </p>
              <div className="flex flex-wrap gap-2">
                {SUPPORTED_CLIENTS.map((client) => (
                  <span
                    key={client.name}
                    className="inline-flex items-center gap-1.5 rounded-rex-sm border border-rex-border bg-rex-panel px-2.5 py-1 text-xs font-medium text-rex-text-body"
                  >
                    {client.icon ? (
                      <img src={client.icon} alt="" width={14} height={14} className="h-3.5 w-3.5" />
                    ) : (
                      <span className="inline-flex h-3.5 w-3.5 items-center justify-center rounded bg-rex-panel-strong text-[9px] font-bold text-rex-text-muted">
                        {client.code}
                      </span>
                    )}
                    <span>{client.name}</span>
                  </span>
                ))}
              </div>
            </div>
          </div>

          <div className="rounded-rex-lg border border-rex-border bg-rex-panel p-2 shadow-sm">
            <img
              src="/assets/media/aios/live-home.png"
              alt="AIOS Console Home"
              width={1440}
              height={900}
              className="w-full h-auto rounded-rex-md border border-rex-border"
            />
          </div>
        </div>
      </section>

      <section className="mx-auto max-w-6xl px-4 py-12 sm:px-6 lg:px-8">
        <div className="mb-8 text-center">
          <p className="text-xs font-semibold uppercase tracking-widest text-rex-blue">
            {copy.capabilitiesEyebrow}
          </p>
          <h2 className="mt-2 font-rex-display text-2xl sm:text-3xl font-bold text-rex-text">
            {copy.capabilitiesTitle}
          </h2>
        </div>

        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {copy.capabilities.map((cap) => (
            <div
              key={cap.title}
              className="rounded-rex-md border border-rex-border bg-rex-panel p-5"
            >
              <h3 className="font-rex-display text-base font-semibold text-rex-text">
                {cap.title}
              </h3>
              <p className="mt-2 text-sm leading-relaxed text-rex-text-muted">{cap.desc}</p>
            </div>
          ))}
        </div>
      </section>
    </>
  );
}
