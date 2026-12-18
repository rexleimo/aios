import type { Metadata } from 'next';
import '../globals.css';
import { SITE_URL } from '../../lib/site-config';
import { THEME_INIT_SCRIPT } from '../../lib/route-utils';
import { WildSiteProvider } from '../../components/chrome/wild-provider';

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  icons: { icon: '/assets/media/aios/mark.svg' },
};

export default function RootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" data-rw-theme="light" data-rw-wildness="wild" data-rw-recipe="product" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body className="min-h-screen antialiased">
        <WildSiteProvider locale="en">{children}</WildSiteProvider>
      </body>
    </html>
  );
}
