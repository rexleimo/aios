'use client';

import { Card, CardContent, Tabs, Badge } from 'wild-ui';
import type { HomeLocaleCopy } from '../../lib/site-types';

export function ConsoleShowcase({
  eyebrow,
  title,
  desc,
  tabs,
}: {
  eyebrow: string;
  title: string;
  desc: string;
  tabs: HomeLocaleCopy['consoleTabs'];
}) {
  const items = tabs.map((tab) => ({
    value: tab.id,
    label: tab.label,
    content: (
      <Card className="border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <CardContent className="flex flex-col gap-5 p-6">
          <div className="flex flex-wrap items-center gap-3">
            <Badge tone="neutral">{tab.label}</Badge>
            <h3 className="wild-h3">{tab.title}</h3>
          </div>
          <p className="text-sm leading-relaxed text-[var(--rw-muted)]">{tab.desc}</p>
          {tab.img ? (
            <div className="overflow-hidden border-2 border-[var(--rw-strong)] bg-[var(--rw-surface)]">
              <img src={tab.img} alt={tab.title} className="block w-full" />
            </div>
          ) : null}
        </CardContent>
      </Card>
    ),
  }));

  return (
    <section id="console" className="wild-section">
      <div className="wild-container">
        <p className="wild-eyebrow">{eyebrow}</p>
        <h2 className="wild-h2 mt-3">{title}</h2>
        <p className="wild-lede mt-4 mb-8">{desc}</p>
        <Tabs label={eyebrow} items={items} defaultValue={tabs[0]?.id} />
      </div>
    </section>
  );
}
