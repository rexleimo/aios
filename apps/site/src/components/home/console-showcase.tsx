'use client'

import { Card, CardContent, Tabs, Badge } from 'wild-ui'
import type { HomeLocaleCopy } from '../../lib/site-types'

export function ConsoleShowcase({ eyebrow, title, desc, tabs }: { eyebrow: string; title: string; desc: string; tabs: HomeLocaleCopy['consoleTabs'] }) {
  const items = tabs.map((tab) => ({
    value: tab.id,
    label: tab.label,
    content: (
      <Card>
        <CardContent className="flex flex-col gap-4 p-6">
          <div className="flex items-center gap-2">
            <Badge tone="info">{tab.label}</Badge>
            <h3 className="text-lg font-semibold">{tab.title}</h3>
          </div>
          <p className="text-sm text-[var(--rw-muted)]">{tab.desc}</p>
        </CardContent>
      </Card>
    ),
  }))

  return (
    <section id="console" className="wild-section">
      <div className="wild-container">
        <p className="wild-eyebrow">{eyebrow}</p>
        <h2 className="wild-h2 mt-2">{title}</h2>
        <p className="mt-3 mb-8 max-w-2xl text-[var(--rw-muted)]">{desc}</p>
        <Tabs label={eyebrow} items={items} defaultValue={tabs[0]?.id} />
      </div>
    </section>
  )
}
