"use client";

import { useEffect, useState } from "react";
import { BookOpen, Eye, Minus, Plus } from "lucide-react";
import { Badge, Button, IconButton } from "wild-ui";
import { UI_STRINGS } from "../../lib/site-config";
import type { Locale } from "../../lib/site-types";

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
  const [scale, setScale] = useState(1);

  useEffect(() => {
    document.documentElement.style.setProperty("--wild-reader-scale", String(scale));
  }, [scale]);

  return (
    <div className="wild-toolbar mb-6 justify-between border-y-2 border-[var(--rw-grid)] bg-[var(--rw-recessed)] px-4 py-2.5">
      <Badge tone="neutral">
        <BookOpen className="h-3.5 w-3.5" />
        <span>{`${readMinutes} ${t.minRead}`}</span>
      </Badge>
      <div className="flex flex-wrap items-center gap-2">
        <div className="inline-flex items-center gap-1.5">
          <IconButton
            variant="outline"
            size="icon"
            aria-label="Decrease font"
            onClick={() => setScale((s) => Math.max(0.85, +(s - 0.05).toFixed(2)))}
          >
            <Minus className="h-4 w-4" />
          </IconButton>
          <span className="wild-meta w-11 text-center">{`${Math.round(scale * 100)}%`}</span>
          <IconButton
            variant="outline"
            size="icon"
            aria-label="Increase font"
            onClick={() => setScale((s) => Math.min(1.3, +(s + 0.05).toFixed(2)))}
          >
            <Plus className="h-4 w-4" />
          </IconButton>
        </div>
        <Button
          variant={focus ? "primary" : "outline"}
          size="sm"
          onClick={onToggleFocus}
        >
          <Eye className="h-4 w-4" />
          <span>{focus ? t.exitFocus : t.focusMode}</span>
        </Button>
      </div>
    </div>
  );
}
