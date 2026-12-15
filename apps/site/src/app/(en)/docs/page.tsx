import type { Metadata } from 'next';
import { getAllDocs, getDocBySlug, readRepoVersion } from '../../../lib/content-loader';
import { UI_STRINGS } from '../../../lib/site-config';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { SiteHeader } from '../../../components/chrome/site-header';
import { SiteFooter } from '../../../components/chrome/site-footer';
import { DocsIndexView } from '../../../components/reader/docs-index-view';

export function generateMetadata(): Metadata {
  const t = UI_STRINGS.en;
  return buildPageMetadata({
    locale: 'en',
    title: `${t.docsTitle} — AIOS`,
    description: t.docsSubtitle,
    suffix: 'docs',
  });
}

export default function EnDocsIndexPage() {
  const version = readRepoVersion();
  const allDocs = getAllDocs('en');
  const introDoc = getDocBySlug('en', 'index');

  return (
    <>
      <SiteHeader locale="en" version={version} suffix="docs" />
      <DocsIndexView locale="en" version={version} allDocs={allDocs} introDoc={introDoc} />
      <SiteFooter locale="en" version={version} />
    </>
  );
}
