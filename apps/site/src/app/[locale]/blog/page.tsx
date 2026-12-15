import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import { getAllBlogs, readRepoVersion } from '../../../lib/content-loader';
import { parseNonDefaultLocale } from '../../../lib/route-utils';
import { UI_STRINGS } from '../../../lib/site-config';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { SiteHeader } from '../../../components/chrome/site-header';
import { SiteFooter } from '../../../components/chrome/site-footer';
import { BlogIndexView } from '../../../components/reader/blog-index-view';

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
    title: `${t.blogTitle} — AIOS`,
    description: t.blogSubtitle,
    suffix: 'blog',
  });
}

export default async function LocalizedBlogIndexPage({ params }: PageProps) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const version = readRepoVersion();
  const posts = getAllBlogs(locale);
  const t = UI_STRINGS[locale];

  return (
    <>
      <SiteHeader locale={locale} version={version} suffix="blog" />
      <BlogIndexView
        locale={locale}
        posts={posts}
        title={t.blogTitle}
        subtitle={t.blogSubtitle}
        allTagsLabel={t.allTags}
        minReadLabel={t.minRead}
        readArticleLabel={t.readArticle}
      />
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
