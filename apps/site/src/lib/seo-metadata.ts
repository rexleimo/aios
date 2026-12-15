import type { Metadata } from 'next';
import { LOCALES, SITE_URL, localeHref } from './site-config';
import type { BlogItem, DocItem, Locale } from './site-types';

const SITE_NAME = 'AIOS';
const OG_IMAGE = '/assets/media/aios/og.png';

const LOCALE_MAP: Record<Locale, string> = {
  en: 'en_US',
  zh: 'zh_CN',
  ja: 'ja_JP',
  ko: 'ko_KR',
};

export function buildAlternates(
  locale: Locale,
  suffix: string,
  available: Locale[] = [...LOCALES],
): NonNullable<Metadata['alternates']> {
  const languages: Record<string, string> = {};
  for (const loc of available) {
    languages[loc] = `${SITE_URL}${localeHref(loc, suffix)}`;
  }
  const defaultLoc = available.includes('en') ? 'en' : available[0];
  languages['x-default'] = `${SITE_URL}${localeHref(defaultLoc, suffix)}`;

  return {
    canonical: `${SITE_URL}${localeHref(locale, suffix)}`,
    languages,
  };
}

export interface PageMetadataInput {
  locale: Locale;
  title: string;
  description: string;
  suffix: string;
  type?: 'website' | 'article';
  publishedTime?: string;
  availableLocales?: Locale[];
}

export function buildPageMetadata({
  locale,
  title,
  description,
  suffix,
  type = 'website',
  publishedTime,
  availableLocales,
}: PageMetadataInput): Metadata {
  const url = `${SITE_URL}${localeHref(locale, suffix)}`;
  const sharedOg = {
    url,
    siteName: SITE_NAME,
    title,
    description,
    locale: LOCALE_MAP[locale],
    images: [{ url: OG_IMAGE, width: 1800, height: 945, alt: title }],
  };

  const openGraph: NonNullable<Metadata['openGraph']> =
    type === 'article'
      ? {
          ...sharedOg,
          type: 'article',
          ...(publishedTime ? { publishedTime } : {}),
        }
      : {
          ...sharedOg,
          type: 'website',
        };

  return {
    title,
    description,
    alternates: buildAlternates(locale, suffix, availableLocales),
    openGraph,
    twitter: {
      card: 'summary_large_image',
      title,
      description,
      images: [OG_IMAGE],
    },
  };
}

export function buildHomeJsonLd(locale: Locale, version: string, description: string): Record<string, unknown>[] {
  const url = `${SITE_URL}${localeHref(locale)}`;
  return [
    {
      '@context': 'https://schema.org',
      '@type': 'SoftwareApplication',
      name: SITE_NAME,
      url,
      description,
      applicationCategory: 'DeveloperApplication',
      operatingSystem: 'macOS, Windows, Linux',
      softwareVersion: version,
      downloadUrl: 'https://github.com/rexleimo/aios/releases/latest',
      license: 'https://opensource.org/licenses/MIT',
      isAccessibleForFree: true,
      offers: {
        '@type': 'Offer',
        price: '0',
        priceCurrency: 'USD',
      },
      sameAs: ['https://github.com/rexleimo/aios'],
    },
    {
      '@context': 'https://schema.org',
      '@type': 'WebSite',
      name: SITE_NAME,
      url,
      inLanguage: LOCALE_MAP[locale],
    },
  ];
}

export function buildDocJsonLd(locale: Locale, doc: DocItem): Record<string, unknown>[] {
  const suffix = doc.slug === 'index' ? 'docs' : `docs/${doc.slug}`;
  const url = `${SITE_URL}${localeHref(locale, suffix)}`;
  return [
    {
      '@context': 'https://schema.org',
      '@type': 'TechArticle',
      headline: doc.title,
      description: doc.description,
      url,
      inLanguage: LOCALE_MAP[locale],
      author: { '@type': 'Organization', name: 'RexAI', url: SITE_URL },
      publisher: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL },
    },
    {
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: SITE_NAME, item: `${SITE_URL}${localeHref(locale)}` },
        { '@type': 'ListItem', position: 2, name: 'Docs', item: `${SITE_URL}${localeHref(locale, 'docs')}` },
        { '@type': 'ListItem', position: 3, name: doc.title, item: url },
      ],
    },
  ];
}

export function buildBlogJsonLd(locale: Locale, post: BlogItem): Record<string, unknown>[] {
  const url = `${SITE_URL}${localeHref(locale, `blog/${post.slug}`)}`;
  return [
    {
      '@context': 'https://schema.org',
      '@type': 'BlogPosting',
      headline: post.title,
      description: post.description,
      datePublished: post.date || undefined,
      url,
      inLanguage: LOCALE_MAP[locale],
      keywords: post.tags.join(', ') || undefined,
      author: { '@type': 'Organization', name: 'RexAI Team', url: SITE_URL },
      publisher: { '@type': 'Organization', name: SITE_NAME, url: SITE_URL },
      image: `${SITE_URL}${OG_IMAGE}`,
    },
    {
      '@context': 'https://schema.org',
      '@type': 'BreadcrumbList',
      itemListElement: [
        { '@type': 'ListItem', position: 1, name: SITE_NAME, item: `${SITE_URL}${localeHref(locale)}` },
        { '@type': 'ListItem', position: 2, name: 'Blog', item: `${SITE_URL}${localeHref(locale, 'blog')}` },
        { '@type': 'ListItem', position: 3, name: post.title, item: url },
      ],
    },
  ];
}
