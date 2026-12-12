'use client';

import { t } from '../../../i18n/t.mjs';
// 状态驱动的三步引导。只负责呈现与派发动作；状态派生在 lib/gateway-setup-guide.mjs。
// 它接收 GatewayControl 已读到的 status，不自己发请求，不重复推导运行/就绪状态。
import { Check, ChevronRight } from 'lucide-react';
import { deriveSetupGuide } from '../../../lib/gateway-setup-guide.mjs';
import type { GatewayStatus } from './gateway-control';
import { Button, Panel } from '../console-ui';

export type GuideActionKind = 'start' | 'providers' | 'models' | 'assignment' | 'connect' | 'ready' | 'draft' | 'retry' | 'reload';

export function GatewaySetupGuide({
  status,
  dirty,
  pending,
  busy,
  error,
  canConnect,
  onAction,
  children,
}: {
  children?: React.ReactNode;
  dirty: boolean;
  status: GatewayStatus | null;
  pending: boolean;
  busy: boolean;
  error: string;
  canConnect: boolean;
  onAction: (kind: GuideActionKind) => void;
}) {
  const guide = deriveSetupGuide(status, {
    pending, error, dirty,
    ...(status?.configuredModelCount !== undefined ? { modelCount: status.configuredModelCount } : {}),
  });
  const label = guide.nextAction.label;
  const blocked = busy || guide.kind === 'loading' || (guide.kind === 'connect' && !canConnect);

  const showSteps = guide.kind !== 'ready' && guide.kind !== 'draft';
  return (
    <Panel className="@container col-span-full min-w-0 p-5">
      {children}
      {showSteps && (
        <div className="mt-4 grid min-w-0 items-center gap-3 border-t border-rex-border pt-4 @4xl:grid-cols-[1fr_auto]">
          <div className="flex min-h-14 items-center justify-between gap-2 @4xl:min-h-8">
            <h2 className="min-w-0 text-sm font-medium">{guide.title}</h2>
            {label && <Button size="sm" className="shrink-0" variant={guide.kind === 'providers' ? 'outline' : 'default'}
              disabled={blocked} onClick={() => onAction(guide.kind as GuideActionKind)}>
              {label}<ChevronRight size={14} />
            </Button>}
          </div>
          <ol className="grid min-w-0 grid-cols-3 gap-1 @4xl:flex @4xl:gap-5" aria-label={t("接入步骤")}>
            {guide.steps.map((step, index) => (
              <li key={step.key} title={step.detail} aria-current={step.state === 'next' ? 'step' : undefined}
                className="flex min-w-0 flex-col items-center gap-1 text-center text-xs text-rex-text-muted @4xl:flex-row">
                <span aria-hidden className={`grid size-5 shrink-0 place-items-center rounded-full text-[11px] font-semibold ${
                  step.state === 'done' ? 'bg-rex-green/15 text-rex-green' : step.state === 'next' ? 'bg-rex-cyan text-white' : 'bg-rex-panel text-rex-text-muted'}`}>
                  {step.state === 'done' ? <Check size={13} /> : index + 1}
                </span>
                <span className={step.state === 'next' ? 'font-semibold text-rex-cyan' : undefined}>{step.title}</span>
                <span className="sr-only">{step.state === 'done' ? t("已完成") : step.state === 'next' ? t("下一步") : t("待办")}</span>
              </li>
            ))}
          </ol>
        </div>
      )}
    </Panel>
  );
}
