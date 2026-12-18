"use client";

import { useEffect, useState } from "react";
import { Card, CardContent } from "wild-ui";
import type { TocHeading } from "../../lib/site-types";

export function TocRail({ title, headings }: { title: string; headings: TocHeading[] }) {
  const [activeId, setActiveId] = useState<string | null>(null);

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
      { rootMargin: "-96px 0px -60% 0px", threshold: 0.1 }
    );

    for (const heading of headings) {
      const el = document.getElementById(heading.id);
      if (el) observer.observe(el);
    }

    return () => observer.disconnect();
  }, [headings]);

  if (headings.length === 0) return null;

  return (
    <aside className="sticky top-24 hidden max-h-[calc(100vh-7rem)] w-full min-w-0 overflow-y-auto xl:block">
      <Card density="compact" className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <CardContent className="p-4">
          <p className="wild-eyebrow mb-3">{title}</p>
          <nav aria-label={title}>
            <ul className="space-y-1 border-l border-[var(--rw-grid)]">
              {headings.map((heading) => (
                <li key={heading.id}>
                  <a
                    href={`#${heading.id}`}
                    className={`-ml-px block border-l-2 py-1.5 pr-2 text-xs leading-snug transition-colors ${
                      activeId === heading.id
                        ? "border-[var(--rw-strong)] bg-[var(--rw-selection)] font-semibold text-[var(--rw-selection-ink)]"
                        : "border-transparent text-[var(--rw-muted)] hover:border-[var(--rw-outline)] hover:text-[var(--rw-ink)]"
                    }`}
                    style={{ paddingLeft: `${Math.max(0, heading.level - 2) * 0.75 + 0.75}rem` }}
                  >
                    {heading.text}
                  </a>
                </li>
              ))}
            </ul>
          </nav>
        </CardContent>
      </Card>
    </aside>
  );
}
