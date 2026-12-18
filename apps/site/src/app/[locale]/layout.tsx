import type { Metadata } from 'next';
import { notFound } from 'next/navigation';
import '../globals.css';
import { NON_DEFAULT_LOCALES, SITE_URL } from '../../lib/site-config';
import { THEME_INIT_SCRIPT, parseNonDefaultLocale } from '../../lib/route-utils';
import { WildSiteProvider } from '../../components/chrome/wild-provider';

export const dynamicParams = false;

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  icons: { icon: '/assets/media/aios/mark.svg' },
};

export const generateStaticParams = () =>
  NON_DEFAULT_LOCALES.map((locale) => ({ locale }));

export default async function LocaleLayout({
  children,
  params: promiseParams,
}: {
  children: React.ReactNode;
  params: Promise<{ locale: string }>;
}) {
  const { locale: rawLocale } = await promiseParams;

  const locale = parseNonDefaultLocale(rawLocale);
  if (!locale) notFound();

  return (
    <html lang={rawLocale} data-rw-theme="light" data-rw-wildness="wild" data-rw-recipe="product" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body className="min-h-screen antialiased">
        <WildSiteProvider locale={locale}>{children}</WildSiteProvider>
      </body>
    </html>
  );
}
