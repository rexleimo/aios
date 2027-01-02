'use client';

import { ArrowRight, BookOpen } from 'lucide-react';
import { t } from '../../../i18n/t.mjs';
import type { ConsoleFacts } from '../../../lib/console-facts';
import { Button, Panel } from '../console-ui';
import { RecoveryNotice } from '../recovery-notice';

export function MemoryOnboarding({ facts, onOpenAgent, onRetry }: {
  facts: ConsoleFacts;
  onOpenAgent: () => void;
  onRetry: () => void;
}) {
  const failures = facts.degraded.filter((entry) => entry.item === 'memo' || entry.item === 'memoryReport' || entry.item === 'pinned');
  if (failures.length > 0) {
    return <RecoveryNotice
      title={t('memory.recovery.title')}
      message={t('memory.recovery.message')}
      details={failures.map((entry) => `${entry.item}: ${entry.error}`).join('\n')}
      onRetry={onRetry}
    />;
  }
  if (facts.memories.length > 0) return null;
  return (
    <Panel className="mb-6 border-rex-cyan/35 bg-rex-cyan/5 p-5">
      <div className="flex items-start gap-3">
        <BookOpen size={18} className="mt-0.5 shrink-0 text-rex-cyan" aria-hidden="true" />
        <div className="min-w-0">
          <h2 className="text-sm font-semibold">{t('memory.onboarding.title')}</h2>
          <p className="mt-1 text-xs leading-6 text-rex-text-muted">{t('memory.onboarding.body')}</p>
          <div className="mt-3 flex flex-wrap items-center gap-3">
            <Button size="sm" onClick={onOpenAgent}>{t('memory.onboarding.action')} <ArrowRight size={13} /></Button>
            <span className="text-[11px] text-rex-text-muted">{t('memory.onboarding.manual')}</span>
            <code className="break-all rounded-rex-sm border border-rex-border bg-rex-bg px-2 py-1 font-rex-mono text-[11px] text-rex-text-body">~/.aios/bin/aios memo add &quot;...&quot;</code>
          </div>
        </div>
      </div>
    </Panel>
  );
}
