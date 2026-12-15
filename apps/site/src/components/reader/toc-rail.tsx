'use client';

import { useEffect, useState } from 'react';
import type { TocHeading } from '../../lib/site-types';

interface TocRailProps {
  title: string;
  headings: TocHeading[];
}

export function TocRail({ title, headings }: TocRailProps) {
  const [activeId, setActiveId] = useState<string | null>(headings[0]?.id ?? null);

  useEffect(() => {
    if (headings.length === 0) return;

    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setActiveId(entry.target.id);
            break;
          }
        }
      },
      { rootMargin: '-88px 0px -68% 0px' },
    );

    for (const heading of headings) {
      const el = document.getElementById(heading.id);
      if (el) observer.observe(el);
    }

    return () => observer.disconnect();
  }, [headings]);

  if (headings.length === 0) return null;

  return (
    <aside className="hidden xl:block sticky top-24 max-h-[calc(100vh-7rem)] overflow-y-auto pr-2">
      <nav aria-label={title}>
        <p className="mb-3 text-xs font-semibold uppercase tracking-wider text-rex-text-muted">
          {title}
        </p>
        <ul className="space-y-1 border-l border-rex-border">
          {headings.map((heading) => (
            <li key={heading.id} className={heading.level === 3 ? 'pl-3' : ''}>
              <a
                href={`#${heading.id}`}
                className={`-ml-px block border-l-2 py-1 pl-3 text-xs leading-5 transition-colors ${
                  activeId === heading.id
                    ? 'border-rex-blue font-medium text-rex-blue'
                    : 'border-transparent text-rex-text-muted hover:border-rex-text-soft hover:text-rex-text'
                }`}
              >
                {heading.text}
              </a>
            </li>
          ))}
        </ul>
      </nav>
    </aside>
  );
}
