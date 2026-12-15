import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { HOME_COPY } from '../../lib/home-copy';
import { getAllBlogs, readRepoVersion } from '../../lib/content-loader';
import { parseNonDefaultLocale, toBlogSummary } from '../../lib/route-utils';
import { buildHomeJsonLd, buildPageMetadata } from '../../lib/seo-metadata';
import { JsonLd } from '../../components/chrome/json-ld';
import { HomePageView } from '../../components/home/home-page-view';

export async function generateMetadata({
  params,
}: {
  params: Promise<{ locale: string }>;
}): Promise<Metadata> {
  const { locale } = await params;
  const parsed = parseNonDefaultLocale(locale);
  if (!parsed) return {};
  return buildPageMetadata({ locale: parsed, title: HOME_COPY[parsed].metaTitle, description: HOME_COPY[parsed].metaDescription, suffix: '' });
}

export default async function LocalizedHomePage({
  params,
}: {
  params: Promise<{ locale: string }>;
}) {
  const { locale } = await params;
  const parsed = parseNonDefaultLocale(locale);
  if (!parsed) notFound();

  const version = readRepoVersion();
  const latestPosts = getAllBlogs(parsed).slice(0, 4).map(toBlogSummary);
  const copy = HOME_COPY[parsed];

  return (
    <>
      <JsonLd data={buildHomeJsonLd(parsed, version, copy.metaDescription)} />
      <HomePageView
        locale={parsed}
        version={version}
        latestPosts={latestPosts}
      />
    </>
  );
}
