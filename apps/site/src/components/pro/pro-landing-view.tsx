'use client';

import { ArrowUpRight, BookOpen, Check, Layers, ShieldCheck } from 'lucide-react';
import { Badge, Button, Card, CardContent, CardDescription, CardHeader, CardTitle } from 'wild-ui';
import { PRO_COPY } from '../../lib/pro-copy';
import { AIOS_PRO_URL, UI_STRINGS, localeHref } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';
import { SiteFooter } from '../chrome/site-footer';
import { SiteHeader } from '../chrome/site-header';

export function ProLandingView({ locale, version }: { locale: Locale; version: string }) {
  const copy = PRO_COPY[locale];
  const t = UI_STRINGS[locale];

  return (
    <>
      <SiteHeader locale={locale} version={version} suffix="pro" />
      <main>
        <section className="border-b-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
          <div className="wild-container py-16 lg:py-24">
            <div className="grid gap-12 lg:grid-cols-[1.2fr_0.8fr] lg:items-center">
              <div>
                <div className="flex flex-wrap items-center gap-3">
                  <Badge tone="neutral">{t.proBadge}</Badge>
                  <span className="wild-eyebrow">{copy.eyebrow}</span>
                </div>
                <h1 className="wild-h1 mt-5">{copy.h1}</h1>
                <p className="wild-lede mt-5">{copy.lede}</p>
                <div className="mt-8 flex flex-wrap items-center gap-3">
                  <Button
                    variant="primary"
                    size="md"
                    render={<a href={AIOS_PRO_URL} target="_blank" rel="noreferrer" />}
                  >
                    {copy.ctaPrimary}
                    <ArrowUpRight className="h-4 w-4 shrink-0" />
                  </Button>
                  <Button
                    variant="outline"
                    size="md"
                    render={<a href={localeHref(locale, 'docs')} />}
                  >
                    <BookOpen className="h-4 w-4 shrink-0" />
                    {copy.ctaSecondary}
                  </Button>
                </div>
              </div>

              <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-surface)] shadow-[var(--rw-card-shadow)]">
                <div className="flex items-center justify-between border-b-2 border-[var(--rw-strong)] bg-[var(--rw-accent)] px-4 py-3 text-[var(--rw-on-accent)]">
                  <span className="font-mono text-xs font-bold uppercase tracking-wider">
                    {copy.domainHint}
                  </span>
                  <ShieldCheck className="h-4 w-4" />
                </div>
                <CardContent className="space-y-4 p-6">
                  <p className="font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-strong)]">
                    {copy.spotlightTitle}
                  </p>
                  <ul className="space-y-3 text-sm leading-relaxed text-[var(--rw-ink)]">
                    {copy.spotlightPoints.map((point) => (
                      <li key={point} className="flex items-start gap-2.5">
                        <span className="mt-0.5 inline-flex h-5 w-5 shrink-0 items-center justify-center border-2 border-[var(--rw-strong)] bg-[var(--rw-selection)] text-[var(--rw-selection-ink)]">
                          <Check className="h-3 w-3" />
                        </span>
                        <span>{point}</span>
                      </li>
                    ))}
                  </ul>
                  <div className="border-t-2 border-[var(--rw-grid)] pt-4">
                    <a
                      href={AIOS_PRO_URL}
                      target="_blank"
                      rel="noreferrer"
                      className="inline-flex items-center gap-1.5 font-mono text-xs font-bold text-[var(--rw-strong)] underline decoration-[var(--rw-accent)] decoration-2 underline-offset-4 hover:bg-[var(--rw-selection)]"
                    >
                      {AIOS_PRO_URL}
                      <ArrowUpRight className="h-3.5 w-3.5" />
                    </a>
                  </div>
                </CardContent>
              </Card>
            </div>
          </div>
        </section>

        <section className="wild-section">
          <div className="wild-container">
            <p className="wild-eyebrow text-center">{copy.highlightsEyebrow}</p>
            <h2 className="wild-h2 mt-3 mb-12 text-center">{copy.highlightsTitle}</h2>
            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {copy.highlights.map((item) => (
                <Card
                  key={item.tag}
                  className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-6 shadow-[var(--rw-card-shadow)]"
                >
                  <CardHeader className="p-0">
                    <Badge tone="neutral">{item.tag}</Badge>
                    <CardTitle className="wild-h3 mt-1">{item.title}</CardTitle>
                    <CardDescription className="text-sm leading-relaxed">{item.desc}</CardDescription>
                  </CardHeader>
                </Card>
              ))}
            </div>
          </div>
        </section>

        <section className="wild-section">
          <div className="wild-container">
            <p className="wild-eyebrow text-center">{copy.compareEyebrow}</p>
            <h2 className="wild-h2 mt-3 mb-10 text-center">{copy.compareTitle}</h2>
            <div className="overflow-x-auto border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] shadow-[var(--rw-card-shadow)]">
              <table className="w-full border-collapse text-left text-sm">
                <thead>
                  <tr className="border-b-2 border-[var(--rw-strong)]">
                    <th className="bg-[var(--rw-recessed)] px-5 py-3.5 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-strong)]">
                      {copy.compareHeaders[0]}
                    </th>
                    <th className="border-l-2 border-[var(--rw-strong)] bg-[var(--rw-recessed)] px-5 py-3.5 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-strong)]">
                      {copy.compareHeaders[1]}
                    </th>
                    <th className="border-l-2 border-[var(--rw-strong)] bg-[var(--rw-accent)] px-5 py-3.5 font-mono text-xs font-bold uppercase tracking-wider text-[var(--rw-on-accent)]">
                      {copy.compareHeaders[2]}
                    </th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--rw-grid)]">
                  {copy.compareRows.map((row) => (
                    <tr key={row.feature}>
                      <td className="px-5 py-3.5 font-semibold text-[var(--rw-strong)]">{row.feature}</td>
                      <td className="border-l-2 border-[var(--rw-strong)] px-5 py-3.5 text-[var(--rw-muted)]">
                        {row.core}
                      </td>
                      <td className="border-l-2 border-[var(--rw-strong)] bg-[var(--rw-selection)]/40 px-5 py-3.5 font-medium text-[var(--rw-ink)]">
                        {row.pro}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </section>

        <section className="wild-section border-b-0">
          <div className="wild-container">
            <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] shadow-[var(--rw-overlay-shadow)]">
              <CardContent className="flex flex-col items-start justify-between gap-6 p-6 sm:p-8 lg:flex-row lg:items-center">
                <div className="max-w-2xl">
                  <div className="flex items-center gap-2">
                    <Layers className="h-4 w-4 text-[var(--rw-strong)]" />
                    <span className="wild-eyebrow">{copy.bottomEyebrow}</span>
                  </div>
                  <h2 className="wild-h2 mt-3">{copy.bottomTitle}</h2>
                  <p className="mt-3 text-sm leading-relaxed text-[var(--rw-muted)]">
                    {copy.bottomDesc}
                  </p>
                </div>
                <Button
                  variant="primary"
                  size="md"
                  render={<a href={AIOS_PRO_URL} target="_blank" rel="noreferrer" />}
                >
                  {copy.bottomCta}
                  <ArrowUpRight className="h-4 w-4 shrink-0" />
                </Button>
              </CardContent>
            </Card>
          </div>
        </section>
      </main>
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
