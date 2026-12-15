"use client"

import { useState } from "react"
import { Badge, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from "wild-ui"
import type { HomeLocaleCopy } from "../../lib/site-types"

type WorkflowMode = HomeLocaleCopy["workflowModes"][number]

export function WorkflowSwitcher({ eyebrow, title, desc, modes }: { eyebrow: string; title: string; desc: string; modes: HomeLocaleCopy["workflowModes"] }) {
  const [activeId, setActiveId] = useState<string>(modes[0].id)
  const activeMode: WorkflowMode = modes.find((m: WorkflowMode) => m.id === activeId)!

  return (
    <section id="workflow" className="py-20">
      <p className="text-sm font-semibold uppercase tracking-widest text-[var(--rw-accent)]">{eyebrow}</p>
      <h2 className="mt-2 font-serif text-3xl md:text-4xl lg:text-5xl">{title}</h2>
      <p className="mt-4 max-w-2xl text-lg text-[var(--rw-muted)]">{desc}</p>

      <Segmented
        label={eyebrow}
        options={modes.map((m: WorkflowMode) => ({ value: m.id, label: m.label }))}
        value={activeId}
        onValueChange={setActiveId}
      />

      <Card className="mt-6 border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
        <CardHeader>
          <div className="flex items-center gap-3">
            <Badge>{activeMode.badge}</Badge>
            <CardTitle>{activeMode.label}</CardTitle>
          </div>
          <CardDescription>{activeMode.summary}</CardDescription>
        </CardHeader>
        <CardContent>
          <ol className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
            {activeMode.steps.map((step: string, i: number) => (
              <li key={i} className="flex items-start gap-3 rounded-lg border border-[var(--rw-border)] p-4">
                <span className="flex h-7 w-7 shrink-0 items-center justify-center rounded-full bg-[var(--rw-accent)] text-sm font-bold text-white">
                  {i + 1}
                </span>
                <span className="text-sm leading-relaxed">{step}</span>
              </li>
            ))}
          </ol>
        </CardContent>
      </Card>
    </section>
  )
}
