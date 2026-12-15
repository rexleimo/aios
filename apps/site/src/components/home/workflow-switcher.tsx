'use client';

import { useState } from 'react';
import { Zap, ShieldCheck, ListChecks, CheckCircle2 } from 'lucide-react';
import type { HomeLocaleCopy } from '../../lib/site-types';

interface WorkflowSwitcherProps {
  eyebrow: string;
  title: string;
  desc: string;
  modes: HomeLocaleCopy['workflowModes'];
}

const modeIcons = [Zap, ShieldCheck, ListChecks] as const;

export function WorkflowSwitcher({ eyebrow, title, desc, modes }: WorkflowSwitcherProps) {
  const [activeIndex, setActiveIndex] = useState(0);
  const activeMode = modes[activeIndex] ?? modes[0];
  const ActiveIcon = modeIcons[activeIndex] ?? Zap;

  return (
    <section id="workflow" className="mx-auto max-w-6xl px-4 py-16 sm:px-6 lg:px-8">
      <div className="mx-auto max-w-3xl text-center mb-10">
        <p className="text-xs font-semibold uppercase tracking-widest text-rex-blue mb-2">
          {eyebrow}
        </p>
        <h2 className="font-rex-display text-2xl sm:text-3xl font-bold text-rex-text mb-3">
          {title}
        </h2>
        <p className="text-base text-rex-text-muted">{desc}</p>
      </div>

      <div className="mx-auto max-w-3xl flex flex-wrap justify-center gap-2 mb-6" role="tablist">
        {modes.map((mode, i) => {
          const Icon = modeIcons[i] ?? Zap;
          const isActive = i === activeIndex;
          return (
            <button
              key={mode.id}
              type="button"
              role="tab"
              aria-selected={isActive}
              onClick={() => setActiveIndex(i)}
              className={`inline-flex items-center gap-2 px-4 py-2.5 rounded-rex-md text-sm font-medium border transition-colors cursor-pointer ${
                isActive
                  ? 'border-rex-blue bg-rex-blue/10 text-rex-blue'
                  : 'border-rex-border bg-rex-panel text-rex-text-muted hover:text-rex-text'
              }`}
            >
              <Icon className="h-4 w-4" aria-hidden="true" />
              <span>{mode.label}</span>
            </button>
          );
        })}
      </div>

      <div className="mx-auto max-w-3xl rounded-rex-lg border border-rex-border bg-rex-panel p-6 sm:p-8">
        <div className="flex items-start gap-4 mb-6">
          <div className="shrink-0 flex items-center justify-center h-10 w-10 rounded-full bg-rex-blue/10 text-rex-blue">
            <ActiveIcon className="h-5 w-5" aria-hidden="true" />
          </div>
          <div>
            <span className="inline-block px-2.5 py-0.5 text-[11px] font-semibold uppercase tracking-wider rounded-full bg-rex-blue/10 text-rex-blue mb-2">
              {activeMode.badge}
            </span>
            <p className="text-sm sm:text-base text-rex-text-body leading-relaxed">
              {activeMode.summary}
            </p>
          </div>
        </div>

        <ol className="space-y-3">
          {activeMode.steps.map((step, i) => (
            <li
              key={step}
              className="flex items-start gap-3 rounded-rex-sm border border-rex-border bg-rex-bg-elevated px-4 py-3"
            >
              <CheckCircle2 className="h-4 w-4 text-rex-green shrink-0 mt-0.5" aria-hidden="true" />
              <span className="text-sm text-rex-text-body">
                <strong className="font-rex-mono text-xs text-rex-text-muted mr-2">{i + 1}.</strong>
                {step}
              </span>
            </li>
          ))}
        </ol>
      </div>
    </section>
  );
}
