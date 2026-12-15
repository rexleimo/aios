import type { Metadata } from 'next';
import { HOME_COPY } from '../../lib/home-copy';
import { getAllBlogs, readRepoVersion } from '../../lib/content-loader';
import { toBlogSummary } from '../../lib/route-utils';
import { buildHomeJsonLd, buildPageMetadata } from '../../lib/seo-metadata';
import { JsonLd } from '../../components/chrome/json-ld';
import { HomePageView } from '../../components/home/home-page-view';

export function generateMetadata(): Metadata {
  return buildPageMetadata({
    locale: 'en',
    title: HOME_COPY.en.metaTitle,
    description: HOME_COPY.en.metaDescription,
    suffix: '',
  });
}

export default function EnHomePage() {
  const version = readRepoVersion();
  const latestPosts = getAllBlogs('en').slice(0, 4).map(toBlogSummary);

  return (
    <>
      <JsonLd data={buildHomeJsonLd('en', version, HOME_COPY.en.metaDescription)} />
      <HomePageView locale="en" version={version} latestPosts={latestPosts} />
    </>
  );
}
