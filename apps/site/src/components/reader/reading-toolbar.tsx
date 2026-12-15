'use client';

import { useEffect, useState } from 'react';
import { BookOpen, Eye, Minus, Plus } from 'lucide-react';
import { Badge, Button, IconButton, Segmented, type Wildness } from 'wild-ui';
import { useWildSite } from '../chrome/wild-provider';
import { UI_STRINGS } from '../../lib/site-config';
import type { Locale } from '../../lib/site-types';

export function ReadingToolbar({
  locale,
  readMinutes,
  focus,
  onToggleFocus,
}: {
  locale: Locale;
  readMinutes: number;
  focus: boolean;
  onToggleFocus: () => void;
}) {
  const t = UI_STRINGS[locale];
  const [wildness, setWildness] = useState<Wildness>('standard');
  const [scale, setScale] = useState(1);

  useEffect(() => {
    document.documentElement.style.setProperty('--wild-reader-scale', String(scale));
  }, [scale]);

  return (
    <div className="flex items-center gap-3 px-4 py-2 bg-paper border-b border-border">
      <Badge tone="info">
        <BookOpen className="h-3 w-3" /> {readMinutes} {t.minRead}
      </Badge>

      <Segmented
        label="Style"
        options={[
          { value: 'restrained', label: 'Soft' },
          { value: 'standard', label: 'Std' },
          { value: 'wild', label: 'Wild' },
        ]}
        value={wildness}
        onValueChange={(v) => setWildness(v as Wildness)}
      />

      <div className="flex items-center gap-1">
        <IconButton
          aria-label="Decrease text size"
          onClick={() => setScale((s) => Math.max(0.8, +(s - 0.1).toFixed(1)))}
        >
          <Minus className="h-4 w-4" />
        </IconButton>
        <span className="text-xs tabular-nums w-8 text-center">{Math.round(scale * 100)}%</span>
        <IconButton
          aria-label="Increase text size"
          onClick={() => setScale((s) => Math.min(2, +(s + 0.1).toFixed(1)))}
        >
          <Plus className="h-4 w-4" />
        </IconButton>
      </div>

      <Button variant={focus ? 'primary' : 'outline'} size="sm" onClick={onToggleFocus}>
        <Eye className="h-4 w-4" /> {t.focus}
      </Button>
    </div>
  );
}
