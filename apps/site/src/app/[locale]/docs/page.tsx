import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { getAllDocs, getDocBySlug, readRepoVersion } from '../../../lib/content-loader';
import { parseNonDefaultLocale } from '../../../lib/route-utils';
import { UI_STRINGS } from '../../../lib/site-config';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { SiteHeader } from '../../../components/chrome/site-header';
import { SiteFooter } from '../../../components/chrome/site-footer';
import { DocsIndexView } from '../../../components/reader/docs-index-view';

interface PageProps {
  params: Promise<{ locale: string }>;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) return {};
  const t = UI_STRINGS[locale];
  return buildPageMetadata({
    locale,
    title: `${t.docsTitle} — AIOS`,
    description: t.docsSubtitle,
    suffix: 'docs',
  });
}

export default async function LocalizedDocsIndexPage({ params }: PageProps) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const version = readRepoVersion();
  const allDocs = getAllDocs(locale);
  const introDoc = getDocBySlug(locale, 'index');

  return (
    <>
      <SiteHeader locale={locale} version={version} suffix="docs" />
      <DocsIndexView locale={locale} version={version} allDocs={allDocs} introDoc={introDoc} />
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
