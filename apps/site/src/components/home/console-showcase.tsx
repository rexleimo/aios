'use client'

import { Card, CardContent, Tabs, Badge } from 'wild-ui'
import type { HomeLocaleCopy } from '../../lib/site-types'

export function ConsoleShowcase({ eyebrow, title, desc, tabs }: { eyebrow: string; title: string; desc: string; tabs: HomeLocaleCopy['consoleTabs'] }) {
  const items = tabs.map((t: HomeLocaleCopy['consoleTabs'][number]) => ({
    value: t.id,
    label: t.label,
    content: (
      <Card density="flush" className="mt-4 overflow-hidden border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <div className="flex items-center justify-between border-b-2 border-[var(--rw-grid)] bg-[var(--rw-surface)] px-4 py-2.5">
          <span className="font-bold text-[var(--rw-strong)]">{t.title}</span>
          <Badge tone="info">{t.label}</Badge>
        </div>
        <CardContent className="p-4 sm:p-6">
          <p className="mb-4 text-sm text-[var(--rw-muted)]">{t.desc}</p>
          <img src={t.img} alt={t.title} className="w-full border border-[var(--rw-outline)]" />
        </CardContent>
      </Card>
    ),
  }))

  return (
    <section id="console">
      <h2>{title}</h2>
      <p>{desc}</p>
      <Tabs label={eyebrow} items={items} defaultValue={tabs[0]?.id} />
    </section>
  )
}
