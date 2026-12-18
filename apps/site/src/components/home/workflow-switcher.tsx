"use client";

import { useState } from "react";
import { Badge, Card, CardContent, CardHeader, CardTitle, CardDescription, Segmented } from "wild-ui";
import type { HomeLocaleCopy } from "../../lib/site-types";

export function WorkflowSwitcher({
  eyebrow,
  title,
  desc,
  modes,
}: {
  eyebrow: string;
  title: string;
  desc: string;
  modes: HomeLocaleCopy["workflowModes"];
}) {
  const [activeId, setActiveId] = useState<string>(modes[0].id);
  const currentMode = modes.find((m) => m.id === activeId) ?? modes[0];

  return (
    <section id="workflow" className="wild-section">
      <div className="wild-container">
        <p className="wild-eyebrow">{eyebrow}</p>
        <h2 className="wild-h2 mt-3">{title}</h2>
        <p className="wild-lede mt-4 mb-8">{desc}</p>

        <Segmented
          label={eyebrow}
          options={modes.map((m) => ({ value: m.id, label: m.label }))}
          value={activeId}
          onValueChange={(v) => setActiveId(v)}
        />

        <Card className="mt-6 border-2 border-[var(--rw-strong)] bg-[var(--rw-paper)] p-6">
          <CardHeader className="p-0 pb-5">
            <div className="flex flex-wrap items-center gap-3">
              <CardTitle className="wild-h3">{currentMode.label}</CardTitle>
              <Badge tone="neutral">{currentMode.badge}</Badge>
            </div>
            <CardDescription className="text-sm leading-relaxed">{currentMode.summary}</CardDescription>
          </CardHeader>
          <CardContent className="flex flex-col gap-3 p-0">
            {currentMode.steps.map((step, i) => (
              <div
                key={i}
                className="border-2 border-[var(--rw-grid)] bg-[var(--rw-surface)] p-4"
              >
                <div className="flex items-center gap-3">
                  <Badge tone="neutral" className="shrink-0">{i + 1}</Badge>
                  <span className="text-sm font-medium text-[var(--rw-ink)]">{step}</span>
                </div>
              </div>
            ))}
          </CardContent>
        </Card>
      </div>
    </section>
  );
}
