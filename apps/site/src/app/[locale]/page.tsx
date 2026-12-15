import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { HOME_COPY } from '../../lib/home-copy';
import { getAllBlogs, readRepoVersion } from '../../lib/content-loader';
import { parseNonDefaultLocale } from '../../lib/route-utils';
import { buildHomeJsonLd, buildPageMetadata } from '../../lib/seo-metadata';
import { JsonLd } from '../../components/chrome/json-ld';
import { HomePageView } from '../../components/home/home-page-view';

interface PageProps {
  params: Promise<{ locale: string }>;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) return {};
  const copy = HOME_COPY[locale];
  return buildPageMetadata({
    locale,
    title: copy.metaTitle,
    description: copy.metaDescription,
    suffix: '',
  });
}

export default async function LocalizedHomePage({ params }: PageProps) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const version = readRepoVersion();
  const latestPosts = getAllBlogs(locale).slice(0, 4);
  const copy = HOME_COPY[locale];

  return (
    <>
      <JsonLd data={buildHomeJsonLd(locale, version, copy.metaDescription)} />
      <HomePageView locale={locale} version={version} latestPosts={latestPosts} />
    </>
  );
}
