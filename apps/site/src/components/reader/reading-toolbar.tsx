"use client";
import { useEffect, useState } from 'react';
import { BookOpen, Eye, Minus, Plus } from 'lucide-react';
import { Badge, Button, IconButton, Segmented, type Wildness } from 'wild-ui';
import { useWildSite } from '../chrome/wild-provider';
import { UI_STRINGS } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

export function ReadingToolbar({ locale, readMinutes, focus, onToggleFocus }: {
  locale: Locale; readMinutes: number; focus: boolean; onToggleFocus: () => void;
}) {
  const t = UI_STRINGS[locale];
  const { wildness, setWildness } = useWildSite();
  const [scale, setScale] = useState(1);

  useEffect(() => {
    document.documentElement.style.setProperty('--wild-reader-scale', String(scale));
  }, [scale]);

  return (
    <div className="wild-toolbar mb-6 border-y-2 border-[var(--rw-grid)] bg-[var(--rw-surface)] px-3 py-2.5">
      <Badge tone="info"><BookOpen className="h-3 w-3" /> {`${readMinutes} ${t.minRead}`}</Badge>
      <Segmented
        label="Style"
        options={[{ value: 'restrained', label: 'Soft' }, { value: 'standard', label: 'Std' }, { value: 'wild', label: 'Wild' }]}
        value={wildness}
        onValueChange={(v) => setWildness(v as Wildness)}
      />
      <div className="inline-flex items-center gap-1.5">
        <IconButton variant="outline" size="icon" aria-label="Decrease font" onClick={() => setScale((s) => Math.max(0.85, +(s - 0.05).toFixed(2)))}>
          <Minus className="h-4 w-4" />
        </IconButton>
        <span className="wild-meta w-11 text-center">{`${Math.round(scale * 100)}%`}</span>
        <IconButton variant="outline" size="icon" aria-label="Increase font" onClick={() => setScale((s) => Math.min(1.3, +(s + 0.05).toFixed(2)))}>
          <Plus className="h-4 w-4" />
        </IconButton>
      </div>
      <Button variant={focus ? 'primary' : 'outline'} size="sm" className="sm:ml-auto" onClick={onToggleFocus}>
        <Eye className="h-4 w-4" /> {focus ? t.exitFocus : t.focusMode}
      </Button>
    </div>
  );
}
