import type { Metadata } from 'next';
import { PRO_COPY } from '../../../lib/pro-copy';
import { readRepoVersion } from '../../../lib/content-loader';
import { buildPageMetadata } from '../../../lib/seo-metadata';
import { ProLandingView } from '../../../components/pro/pro-landing-view';

export function generateMetadata(): Metadata {
  return buildPageMetadata({
    locale: 'en',
    title: PRO_COPY.en.metaTitle,
    description: PRO_COPY.en.metaDescription,
    suffix: 'pro',
  });
}

export default function EnProPage() {
  const version = readRepoVersion();
  return <ProLandingView locale="en" version={version} />;
}
