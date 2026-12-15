import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { getAllBlogs, readRepoVersion } from '../../../lib/content-loader';
import { parseNonDefaultLocale, toBlogSummary } from '../../../lib/route-utils';
import { UI_STRINGS } from '../../../lib/site-config';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { SiteHeader } from '../../../components/chrome/site-header';
import { SiteFooter } from '../../../components/chrome/site-footer';
import { BlogIndexView } from '../../../components/reader/blog-index-view';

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
    title: UI_STRINGS[locale].blogTitle,
    description: UI_STRINGS[locale].blogSubtitle,
    suffix: 'blog',
  });
}

export default async function LocalizedBlogIndexPage({
  params,
}: {
  params: Promise<{ locale: string }>;
}) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const posts = getAllBlogs(locale).map(toBlogSummary);
  const version = readRepoVersion();

  return (
    <>
      <SiteHeader locale={locale} version={version} suffix="blog" />
      <BlogIndexView locale={locale} posts={posts} title={UI_STRINGS[locale].blogTitle} subtitle={UI_STRINGS[locale].blogSubtitle} allTagsLabel={UI_STRINGS[locale].allTags} minReadLabel={UI_STRINGS[locale].minRead} readArticleLabel={UI_STRINGS[locale].readArticle} />
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
