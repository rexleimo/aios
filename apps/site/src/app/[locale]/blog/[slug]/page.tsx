import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import {
  getAllBlogs,
  getAvailableLocales,
  getBlogBySlug,
  readRepoVersion,
} from '../../../../lib/content-loader';
import { getRelatedPosts, parseNonDefaultLocale } from '../../../../lib/route-utils';
import { NON_DEFAULT_LOCALES } from '../../../../lib/site-config';
import { buildBlogJsonLd, buildPageMetadata } from '../../../../lib/seo-metadata';
import { JsonLd } from '../../../../components/chrome/json-ld';
import { SiteHeader } from '../../../../components/chrome/site-header';
import { SiteFooter } from '../../../../components/chrome/site-footer';
import { BlogPostView } from '../../../../components/reader/blog-post-view';

export const dynamicParams = false;

interface PageProps {
  params: Promise<{ locale: string; slug: string }>;
}

export function generateStaticParams(): Array<{ locale: string; slug: string }> {
  const entries: Array<{ locale: string; slug: string }> = [];
  for (const locale of NON_DEFAULT_LOCALES) {
    for (const post of getAllBlogs(locale)) {
      entries.push({ locale, slug: post.slug });
    }
  }
  return entries;
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { locale: rawLocale, slug } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) return {};
  const post = getBlogBySlug(locale, slug);
  if (!post) return {};
  return buildPageMetadata({
    locale,
    title: `${post.title} — AIOS Blog`,
    description: post.description || post.title,
    suffix: `blog/${slug}`,
    type: 'article',
    publishedTime: post.date || undefined,
    availableLocales: getAvailableLocales('blog', slug),
  });
}

export default async function LocalizedBlogPostPage({ params }: PageProps) {
  const { locale: rawLocale, slug } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  const post = getBlogBySlug(locale, slug);
  if (!post) notFound();

  const version = readRepoVersion();
  const related = getRelatedPosts(getAllBlogs(locale), slug, post.tags, 3);
  const availableLocales = getAvailableLocales('blog', slug);

  return (
    <>
      <JsonLd data={buildBlogJsonLd(locale, post)} />
      <SiteHeader
        locale={locale}
        version={version}
        suffix={`blog/${slug}`}
        availableLocales={availableLocales}
      />
      <BlogPostView locale={locale} post={post} related={related} />
      <SiteFooter locale={locale} version={version} />
    </>
  );
}
