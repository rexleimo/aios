"use client";

import { useState } from "react";
import { Badge, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from "wild-ui";
import type { HomeLocaleCopy } from "../../lib/site-types";

export function WorkflowSwitcher({ eyebrow, title, desc, modes }: { eyebrow: string; title: string; desc: string; modes: HomeLocaleCopy["workflowModes"] }) {
  const [activeId, setActiveId] = useState<string>(modes[0].id);
  const currentMode = modes.find((m) => m.id === activeId)!;

  return (
    <section id="workflow" className="wild-section">
      <div className="wild-container">
        <p className="wild-eyebrow">{eyebrow}</p>
        <h2 className="wild-h2 mt-2">{title}</h2>
        <p className="mt-3 mb-6 max-w-2xl text-[var(--rw-muted)]">{desc}</p>

        <Segmented label={eyebrow} options={modes.map(m => ({ value: m.id, label: m.label }))} value={activeId} onValueChange={(v) => setActiveId(v)} />

        <Card className="mt-6 border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)]">
          <CardHeader>
            <CardTitle>{currentMode.label}</CardTitle>
            <CardDescription>{currentMode.summary}</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3">
            {currentMode.steps.map((step, i) => (
              <div key={i} className="border border-[var(--rw-outline)] bg-[var(--rw-surface)] p-4">
                <div className="flex items-center gap-2">
                  <Badge>{i + 1}</Badge>
                  <span className="font-medium">{step}</span>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </section>
  );
}
