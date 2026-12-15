'use client';

import { useState } from 'react';
import type { HomeLocaleCopy } from '../../lib/site-types';

interface ConsoleShowcaseProps {
  eyebrow: string;
  title: string;
  desc: string;
  tabs: HomeLocaleCopy['consoleTabs'];
}

export function ConsoleShowcase({ eyebrow, title, desc, tabs }: ConsoleShowcaseProps) {
  const [activeIndex, setActiveIndex] = useState(0);
  const active = tabs[activeIndex] ?? tabs[0];

  return (
    <section id="console" className="mx-auto max-w-6xl px-4 py-16 sm:px-6 lg:px-8">
      <div className="rounded-rex-lg border border-rex-border bg-rex-panel p-6 sm:p-10">
        <div className="text-center mb-8">
          <p className="text-xs font-semibold uppercase tracking-widest text-rex-blue">
            {eyebrow}
          </p>
          <h2 className="mt-2 font-rex-display text-2xl sm:text-3xl font-bold text-rex-text">
            {title}
          </h2>
          <p className="mt-3 max-w-2xl mx-auto text-sm sm:text-base text-rex-text-muted">
            {desc}
          </p>
        </div>

        <div role="tablist" aria-label={eyebrow} className="flex flex-wrap justify-center gap-2 mb-8">
          {tabs.map((tab, i) => (
            <button
              key={tab.id}
              role="tab"
              type="button"
              aria-selected={i === activeIndex}
              onClick={() => setActiveIndex(i)}
              className={`px-3.5 py-1.5 rounded-full text-xs sm:text-sm font-medium border transition-colors cursor-pointer ${
                i === activeIndex
                  ? 'border-rex-blue bg-rex-blue text-white'
                  : 'border-rex-border bg-rex-bg-elevated text-rex-text-muted hover:text-rex-text'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>

        <div className="rounded-rex-md border border-rex-border bg-rex-bg-elevated p-4 sm:p-6">
          <div className="mb-4">
            <h3 className="font-rex-display text-lg font-semibold text-rex-text">{active.title}</h3>
            <p className="mt-1 text-sm text-rex-text-muted">{active.desc}</p>
          </div>
          <div className="overflow-hidden rounded-rex-sm border border-rex-border">
            <img
              src={'/assets/media/aios/' + active.img.replace(/^\/assets\/media\/aios\//, '')}
              alt={active.title}
              width={1440}
              height={900}
              loading="lazy"
              className="w-full h-auto"
            />
          </div>
        </div>
      </div>
    </section>
  );
}
