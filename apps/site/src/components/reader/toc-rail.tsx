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
      { rootMargin: "0px 0px -80% 0px", threshold: 0.1 }
    );

    for (const heading of headings) {
      const el = document.getElementById(heading.id);
      if (el) observer.observe(el);
    }

    return () => observer.disconnect();
  }, [headings]);

  if (headings.length === 0) return null;

  return (
    <aside className="sticky top-24 hidden max-h-[calc(100vh-8rem)] w-64 shrink-0 overflow-y-auto lg:block">
      <Card density="compact" className="border border-[var(--rw-outline)] bg-[var(--rw-paper)]">
        <CardContent>
          <p className="mb-3 text-sm font-semibold">{title}</p>
          <nav>
            <ul className="space-y-1">
              {headings.map((heading) => (
                <li key={heading.id}>
                  <a
                    href={`#${heading.id}`}
                    className={`block truncate rounded px-2 py-1 text-sm transition-colors ${
                      activeId === heading.id
                        ? "text-[var(--rw-accent)] font-medium"
                        : "text-[var(--rw-muted)] hover:text-[var(--rw-ink)]"
                    }`}
                    style={{ paddingLeft: `${(heading.level - 1) * 0.75 + 0.5}rem` }}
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
