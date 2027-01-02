'use client';

import { AlertTriangle } from 'lucide-react';
import { t } from '../../i18n/t.mjs';
import { Button, Panel } from './console-ui';

export function RecoveryNotice({
  title,
  message,
  details,
  onRetry,
  retryLabel = t('重试'),
}: {
  title: string;
  message: string;
  details?: string | null;
  onRetry?: () => void;
  retryLabel?: string;
}) {
  return (
    <Panel className="border-rex-orange/40 bg-rex-orange/5 p-4">
      <div className="flex items-start gap-3">
        <AlertTriangle size={17} className="mt-0.5 shrink-0 text-rex-orange" aria-hidden="true" />
        <div className="min-w-0">
          <p className="text-sm font-semibold text-rex-text-body">{title}</p>
          <p className="mt-1 text-xs leading-6 text-rex-text-muted">{message}</p>
        </div>
      </div>
      <div className="mt-3 flex flex-wrap items-center gap-3 pl-7">
        {onRetry && <Button size="sm" variant="outline" onClick={onRetry}>{retryLabel}</Button>}
        {details && (
          <details className="min-w-0 text-[11px] text-rex-text-muted">
            <summary className="cursor-pointer">{t('查看技术详情')}</summary>
            <pre className="mt-2 max-h-32 max-w-full overflow-auto whitespace-pre-wrap break-words rounded-rex-sm border border-rex-border bg-rex-bg p-2 font-rex-mono text-[10px] leading-5 text-rex-danger">{details}</pre>
          </details>
        )}
      </div>
    </Panel>
  );
}
