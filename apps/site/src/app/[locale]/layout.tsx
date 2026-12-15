import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import '../globals.css';
import { NON_DEFAULT_LOCALES, SITE_URL } from '../../lib/site-config';
import { THEME_INIT_SCRIPT, parseNonDefaultLocale } from '../../lib/route-utils';

export const dynamicParams = false;

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  icons: {
    icon: '/assets/media/aios/mark.png',
  },
};

export function generateStaticParams(): Array<{ locale: string }> {
  return NON_DEFAULT_LOCALES.map((locale) => ({ locale }));
}

export default async function LocalizedRootLayout({
  children,
  params,
}: {
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}) {
  const { locale: rawLocale } = await params;
  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  return (
    <html lang={locale} suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body className="min-h-screen bg-rex-bg text-rex-text antialiased">
        {children}
      </body>
    </html>
  );
}
