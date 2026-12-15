import type { Metadata } from 'next';
import { getAllBlogs, readRepoVersion } from '../../../lib/content-loader';
import { toBlogSummary } from '../../../lib/route-utils';
import { UI_STRINGS } from '../../../lib/site-config';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { SiteHeader } from '../../../components/chrome/site-header';
import { SiteFooter } from '../../../components/chrome/site-footer';
import { BlogIndexView } from '../../../components/reader/blog-index-view';

export function generateMetadata(): Metadata {
  const t = UI_STRINGS.en;
  return buildPageMetadata({
    locale: 'en',
    title: `${t.blogTitle} — AIOS`,
    description: t.blogSubtitle,
    suffix: 'blog',
  });
}

export default function EnBlogIndexPage() {
  const version = readRepoVersion();
  const posts = getAllBlogs('en').map(toBlogSummary);
  const t = UI_STRINGS.en;

  return (
    <>
      <SiteHeader locale="en" version={version} suffix="blog" />
      <BlogIndexView locale="en" posts={posts} title={t.blogTitle} subtitle={t.blogSubtitle} allTagsLabel={t.allTags} minReadLabel={t.minRead} readArticleLabel={t.readArticle} />
      <SiteFooter locale="en" version={version} />
    </>
  );
}
