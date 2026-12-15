import type { Metadata } from 'next';
import { HOME_COPY } from '../../lib/home-copy';
import { getAllBlogs, readRepoVersion } from '../../lib/content-loader';
import { buildHomeJsonLd, buildPageMetadata } from '../../lib/seo-metadata';
import { JsonLd } from '../../components/chrome/json-ld';
import { HomePageView } from '../../components/home/home-page-view';

export function generateMetadata(): Metadata {
  const copy = HOME_COPY.en;
  return buildPageMetadata({
    locale: 'en',
    title: copy.metaTitle,
    description: copy.metaDescription,
    suffix: '',
  });
}

export default function EnHomePage() {
  const version = readRepoVersion();
  const latestPosts = getAllBlogs('en').slice(0, 4);
  const copy = HOME_COPY.en;

  return (
    <>
      <JsonLd data={buildHomeJsonLd('en', version, copy.metaDescription)} />
      <HomePageView locale="en" version={version} latestPosts={latestPosts} />
    </>
  );
}
