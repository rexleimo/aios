import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import {
  getAllBlogs,
  getAvailableLocales,
  getBlogBySlug,
  readRepoVersion,
} from '../../../../lib/content-loader';
import { getRelatedPosts } from '../../../../lib/route-utils';
import { buildBlogJsonLd, buildPageMetadata } from '../../../../lib/seo-metadata';
import { JsonLd } from '../../../../components/chrome/json-ld';
import { SiteHeader } from '../../../../components/chrome/site-header';
import { SiteFooter } from '../../../../components/chrome/site-footer';
import { BlogPostView } from '../../../../components/reader/blog-post-view';

export const dynamicParams = false;

interface PageProps {
  params: Promise<{ slug: string }>;
}

export function generateStaticParams(): Array<{ slug: string }> {
  return getAllBlogs('en').map((post) => ({ slug: post.slug }));
}

export async function generateMetadata({ params }: PageProps): Promise<Metadata> {
  const { slug } = await params;
  const post = getBlogBySlug('en', slug);
  if (!post) return {};
  return buildPageMetadata({
    locale: 'en',
    title: `${post.title} — AIOS Blog`,
    description: post.description || post.title,
    suffix: `blog/${slug}`,
    type: 'article',
    publishedTime: post.date || undefined,
    availableLocales: getAvailableLocales('blog', slug),
  });
}

export default async function EnBlogPostPage({ params }: PageProps) {
  const { slug } = await params;
  const post = getBlogBySlug('en', slug);
  if (!post) notFound();

  const version = readRepoVersion();
  const related = getRelatedPosts(getAllBlogs('en'), slug, post.tags, 3);
  const availableLocales = getAvailableLocales('blog', slug);

  return (
    <>
      <JsonLd data={buildBlogJsonLd('en', post)} />
      <SiteHeader
        locale="en"
        version={version}
        suffix={`blog/${slug}`}
        availableLocales={availableLocales}
      />
      <BlogPostView locale="en" post={post} related={related} />
      <SiteFooter locale="en" version={version} />
    </>
  );
}
