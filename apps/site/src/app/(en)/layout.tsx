import type { Metadata } from 'next';
import '../globals.css';
import { SITE_URL } from '../../lib/site-config';
import { THEME_INIT_SCRIPT } from '../../lib/route-utils';

export const metadata: Metadata = {
  metadataBase: new URL(SITE_URL),
  icons: {
    icon: '/assets/media/aios/mark.png',
  },
};

export default function EnRootLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: THEME_INIT_SCRIPT }} />
      </head>
      <body className="min-h-screen bg-rex-bg text-rex-text antialiased">
        {children}
      </body>
    </html>
  );
}
