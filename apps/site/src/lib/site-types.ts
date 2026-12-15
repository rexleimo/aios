export type Locale = 'en' | 'zh' | 'ja' | 'ko';

export interface TocHeading {
  id: string;
  text: string;
  level: 2 | 3;
}

export interface DocItem {
  slug: string;
  title: string;
  description: string;
  html: string;
  headings: TocHeading[];
  readMinutes: number;
  plainText: string;
}

export interface BlogItem {
  slug: string;
  title: string;
  description: string;
  date: string;
  tags: string[];
  category: string;
  html: string;
  headings: TocHeading[];
  readMinutes: number;
  plainText: string;
}

export type BlogSummary = Omit<BlogItem, 'html' | 'plainText' | 'headings'>;

export interface SearchEntry {
  kind: 'doc' | 'blog';
  slug: string;
  url: string;
  title: string;
  description: string;
  snippet: string;
}

export interface DocGroup {
  id: string;
  slugs: string[];
  titles: Record<Locale, string>;
}

export interface HomeLocaleCopy {
  metaTitle: string;
  metaDescription: string;
  eyebrow: string;
  h1: string;
  lede: string;
  ctaInstall: string;
  ctaDocs: string;
  ctaBlog: string;
  clientsLabel: string;
  capabilitiesEyebrow: string;
  capabilitiesTitle: string;
  capabilities: Array<{ title: string; desc: string }>;
  consoleEyebrow: string;
  consoleTitle: string;
  consoleDesc: string;
  consoleTabs: Array<{ id: string; label: string; title: string; desc: string; img: string }>;
  workflowEyebrow: string;
  workflowTitle: string;
  workflowDesc: string;
  workflowModes: Array<{
    id: 'direct' | 'guarded' | 'planned';
    label: string;
    badge: string;
    summary: string;
    steps: string[];
  }>;
  installEyebrow: string;
  installTitle: string;
  installDesc: string;
  latestPostsTitle: string;
}
