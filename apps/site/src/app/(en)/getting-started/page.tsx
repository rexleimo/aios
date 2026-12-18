import type { Metadata } from 'next';
import { SITE_URL } from '../../../lib/site-config';

export const metadata: Metadata = {
  title: 'Redirecting to Getting Started — AIOS Docs',
  robots: { index: false, follow: true },
  alternates: {
    canonical: `${SITE_URL}/docs/getting-started/`,
  },
};

export default function GettingStartedRedirectPage() {
  return (
    <main className="mx-auto flex min-h-[60vh] max-w-xl flex-col items-center justify-center px-4 text-center">
      <meta httpEquiv="refresh" content="0;url=/docs/getting-started/" />
      <p className="text-sm text-[var(--rw-muted)]">
        Redirecting to{' '}
        <a href="/docs/getting-started/" className="font-semibold text-[var(--rw-strong)] underline">
          /docs/getting-started/
        </a>
        ...
      </p>
    </main>
  );
}
