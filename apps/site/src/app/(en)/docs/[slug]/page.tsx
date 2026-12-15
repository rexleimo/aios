import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import {
  getAllDocs,
  getAvailableLocales,
  getDocBySlug,
  readRepoVersion,
} from '../../../../lib/content-loader';
import { getDocNeighbors } from '../../../../lib/route-utils';
import { buildDocJsonLd, buildPageMetadata } from '../../../../lib/seo-metadata';
import { JsonLd } from '../../../../components/chrome/json-ld';
import { SiteHeader } from '../../../../components/chrome/site-header';
import { SiteFooter } from '../../../../components/chrome/site-footer';
import { DocsShell } from '../../../../components/reader/docs-shell';

export const dynamicParams = false;

interface PageProps {
  params: Promise<{ slug: string }>;
}

export function generateStaticParams(): Array<{ slug: string }> {
  return getAllDocs('en')
    .filter((d) => d.slug !== 'index')
    .map((d) => ({ slug: d.slug }));
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { slug } = await params;
  const doc = getDocBySlug('en', slug);
  if (!doc) return {};
  return buildPageMetadata({
    locale: 'en',
    title: `${doc.title} — AIOS Docs`,
    description: doc.description || doc.title,
    suffix: `docs/${slug}`,
    availableLocales: getAvailableLocales('docs', slug),
  });
}

export default async function EnDocPage({ params }: PageProps) {
  const { slug } = await params;
  const doc = getDocBySlug('en', slug);
  if (!doc) notFound();

  const version = readRepoVersion();
  const allDocs = getAllDocs('en');
  const { prevDoc, nextDoc } = getDocNeighbors(allDocs, slug);
  const availableLocales = getAvailableLocales('docs', slug);

  return (
    <>
      <JsonLd data={buildDocJsonLd('en', doc)} />
      <SiteHeader
        locale="en"
        version={version}
        suffix={`docs/${slug}`}
        availableLocales={availableLocales}
      />
      <DocsShell
        locale="en"
        version={version}
        doc={doc}
        allDocs={allDocs}
        prevDoc={prevDoc}
        nextDoc={nextDoc}
      />
      <SiteFooter locale="en" version={version} />
    </>
  );
}
