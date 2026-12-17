import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { PRO_COPY } from '../../../lib/pro-copy';
import { readRepoVersion } from '../../../lib/content-loader';
import { parseNonDefaultLocale } from '../../../lib/route-utils';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { NON_DEFAULT_LOCALES } from '../../../lib/site-config';
import { ProLandingView } from '../../../components/pro/pro-landing-view';

export const dynamicParams = false;

export const generateStaticParams = () =>
  NON_DEFAULT_LOCALES.map((locale) => ({ locale }));

export async function generateMetadata({
  params,
}: {
  params: Promise<{ locale: string }>;
}): Promise<Metadata> {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) return {};
  return buildPageMetadata({
    locale,
    title: PRO_COPY[locale].metaTitle,
    description: PRO_COPY[locale].metaDescription,
    suffix: 'pro',
  });
}

export default async function LocalizedProPage({
  params,
}: {
  params: Promise<{ locale: string }>;
}) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const version = readRepoVersion();
  return <ProLandingView locale={locale} version={version} />;
}
