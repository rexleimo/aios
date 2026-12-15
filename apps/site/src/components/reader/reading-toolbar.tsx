'use client';

import { useCallback, useEffect, useState } from 'react';
import { Maximize2, Minimize2, Minus, Plus, Clock } from 'lucide-react';

type FontScaleStep = -1 | 0 | 1 | 2;

const SCALE_MAP: Record<FontScaleStep, number> = {
  '-1': 0.94,
  0: 1,
  1: 1.08,
  2: 1.16,
};

const STORAGE_KEY = 'rex-reader-scale';

function readStoredStep(): FontScaleStep {
  if (typeof window === 'undefined') return 0;
  const parsed = Number(localStorage.getItem(STORAGE_KEY));
  if (parsed === -1 || parsed === 0 || parsed === 1 || parsed === 2) {
    return parsed as FontScaleStep;
  }
  return 0;
}

function applyScale(step: FontScaleStep) {
  document.documentElement.style.setProperty('--rex-reader-scale', String(SCALE_MAP[step]));
}

interface ReadingToolbarProps {
  readMinutes: number;
  minReadLabel: string;
  focusLabel: string;
  exitFocusLabel: string;
  focus: boolean;
  onToggleFocus: () => void;
}

export function ReadingToolbar({
  readMinutes,
  minReadLabel,
  focusLabel,
  exitFocusLabel,
  focus,
  onToggleFocus,
}: ReadingToolbarProps) {
  const [step, setStep] = useState<FontScaleStep>(0);

  useEffect(() => {
    const stored = readStoredStep();
    setStep(stored);
    applyScale(stored);
  }, []);

  const updateStep = useCallback((next: FontScaleStep) => {
    setStep(next);
    localStorage.setItem(STORAGE_KEY, String(next));
    applyScale(next);
  }, []);

  return (
    <div className="flex flex-wrap items-center justify-between gap-2 rounded-rex-md border border-rex-border bg-rex-panel px-3 py-2">
      <span className="inline-flex items-center gap-1.5 rounded-full bg-rex-bg-elevated border border-rex-border px-2.5 py-0.5 text-xs text-rex-text-muted">
        <Clock className="h-3.5 w-3.5" aria-hidden="true" />
        <span>
          {readMinutes} {minReadLabel}
        </span>
      </span>

      <div className="flex items-center gap-2">
        <div className="inline-flex items-center rounded-rex-sm border border-rex-border bg-rex-bg-elevated px-1">
          <button
            type="button"
            onClick={() => step > -1 && updateStep((step - 1) as FontScaleStep)}
            disabled={step <= -1}
            aria-label="Decrease font size"
            className="inline-flex h-7 w-7 items-center justify-center text-rex-text-muted hover:text-rex-text disabled:opacity-40 cursor-pointer"
          >
            <Minus className="h-3.5 w-3.5" />
          </button>
          <span className="px-1.5 text-[11px] font-rex-mono tabular-nums text-rex-text-muted select-none">
            {Math.round(SCALE_MAP[step] * 100)}%
          </span>
          <button
            type="button"
            onClick={() => step < 2 && updateStep((step + 1) as FontScaleStep)}
            disabled={step >= 2}
            aria-label="Increase font size"
            className="inline-flex h-7 w-7 items-center justify-center text-rex-text-muted hover:text-rex-text disabled:opacity-40 cursor-pointer"
          >
            <Plus className="h-3.5 w-3.5" />
          </button>
        </div>

        <button
          type="button"
          onClick={onToggleFocus}
          aria-pressed={focus}
          className={`h-7 inline-flex items-center gap-1.5 rounded-rex-sm border px-2.5 text-xs font-medium transition-colors cursor-pointer ${
            focus
              ? 'border-rex-blue bg-rex-blue/10 text-rex-blue'
              : 'border-rex-border bg-rex-bg-elevated text-rex-text-muted hover:text-rex-text'
          }`}
        >
          {focus ? <Minimize2 className="h-3.5 w-3.5" /> : <Maximize2 className="h-3.5 w-3.5" />}
          <span>{focus ? exitFocusLabel : focusLabel}</span>
        </button>
      </div>
    </div>
  );
}
