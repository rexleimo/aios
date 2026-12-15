import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import {
  getAllDocs,
  getAvailableLocales,
  getDocBySlug,
  readRepoVersion,
} from '../../../../lib/content-loader';
import { getDocNeighbors, parseNonDefaultLocale } from '../../../../lib/route-utils';
import { NON_DEFAULT_LOCALES } from '../../../../lib/site-config';
import { buildDocJsonLd, buildPageMetadata } from '../../../../lib/seo-metadata';
import { JsonLd } from '../../../../components/chrome/json-ld';
import { SiteHeader } from '../../../../components/chrome/site-header';
import { SiteFooter } from '../../../../components/chrome/site-footer';
import { DocsShell } from '../../../../components/reader/docs-shell';

export const dynamicParams = false;

interface PageProps {
  params: Promise<{ locale: string; slug: string }>;
}

export function generateStaticParams(): Array<{ locale: string; slug: string }> {
  const entries: Array<{ locale: string; slug: string }> = [];
  for (const locale of NON_DEFAULT_LOCALES) {
    for (const doc of getAllDocs(locale)) {
      if (doc.slug !== 'index') {
        entries.push({ locale, slug: doc.slug });
      }
    }
  }
  return entries;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { locale: rawLocale, slug } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) return {};
  const doc = getDocBySlug(locale, slug);
  if (!doc) return {};
  return buildPageMetadata({
    locale,
    title: `${doc.title} — AIOS Docs`,
    description: doc.description || doc.title,
    suffix: `docs/${slug}`,
    availableLocales: getAvailableLocales('docs', slug),
  });
}

export default async function LocalizedDocPage({ params }: PageProps) {
  const { locale: rawLocale, slug } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const doc = getDocBySlug(locale, slug);
  if (!doc) notFound();

  const version = readRepoVersion();
  const allDocs = getAllDocs(locale);
  const { prevDoc, nextDoc } = getDocNeighbors(allDocs, slug);
  const availableLocales = getAvailableLocales('docs', slug);

  return (
    <>
      <JsonLd data={buildDocJsonLd(locale, doc)} />
      <SiteHeader
        locale={locale}
        version={version}
        suffix={`docs/${slug}`}
        availableLocales={availableLocales}
      />
      <DocsShell
        locale={locale}
        version={version}
        doc={doc}
        allDocs={allDocs}
        prevDoc={prevDoc}
        nextDoc={nextDoc}
      />
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
