'use client';

import { t } from '../../../i18n/t.mjs';
import { useEffect, useState } from 'react';
import { Button, Modal } from '../console-ui';
import { RecoveryNotice } from '../recovery-notice';

type SetupAction =
  | 'client.setup.preview'
  | 'client.setup.apply'
  | 'runtime.setup.preview'
  | 'runtime.setup.apply';

interface ActionResult {
  output: string;
  ok: boolean;
  exitCode: number | null;
  preview?: { id: string; expiresAt: number };
}

interface SetupIntegrationProps {
  available: boolean;
  client?: string;
  previewAction: SetupAction;
  applyAction: SetupAction;
  triggerLabel: string;
  dialogTitle: string;
  dialogDescription: string;
  scopeDescription: string;
  doneTitle: string;
  doneDescription: string;
  doneActionLabel: string;
  onDone?: () => void;
}

function readStream(text: string): ActionResult {
  const output: string[] = [];
  let ok = false;
  let exitCode: number | null = null;
  let preview: ActionResult['preview'];
  for (const frame of text.split('\n\n')) {
    const event = frame.match(/^event: ([^\n]+)\ndata: ([^\n]+)$/u);
    if (!event) continue;
    try {
      const payload = JSON.parse(event[2]) as {
        chunk?: string;
        ok?: boolean;
        exitCode?: number;
        preview?: ActionResult['preview'];
      };
      if (event[1] === 'stdout' || event[1] === 'stderr') {
        if (payload.chunk) output.push(payload.chunk);
      } else if (event[1] === 'result') {
        ok = payload.ok === true;
        exitCode = typeof payload.exitCode === 'number' ? payload.exitCode : null;
        if (payload.preview && typeof payload.preview.id === 'string' && typeof payload.preview.expiresAt === 'number') {
          preview = payload.preview;
        }
      }
    } catch {
      output.push(frame);
    }
  }
  return { output: output.join(''), ok, exitCode, preview };
}

async function runAction(
  id: SetupAction,
  client: string | undefined,
  confirm = false,
  previewId?: string,
): Promise<ActionResult> {
  const response = await fetch(`/api/actions/${id}`, {
    method: 'POST',
    headers: { 'content-type': 'application/json' },
    body: JSON.stringify({
      ...(client ? { client } : {}),
      ...(confirm ? { confirm: true } : {}),
      ...(previewId ? { previewId } : {}),
    }),
  });
  const text = await response.text();
  if (!response.ok) {
    try {
      const body = JSON.parse(text) as { detail?: string; error?: string };
      throw new Error(body.detail || body.error || t("接入请求失败。"));
    } catch (error) {
      if (error instanceof Error && error.message !== text) throw error;
      throw new Error(t("接入请求失败。"));
    }
  }
  const result = readStream(text);
  if (!result.ok) throw new Error(`${t("接入命令失败。")}${result.exitCode === null ? '' : ` (${result.exitCode})`}`);
  return result;
}

export function SetupIntegration({
  available,
  client,
  previewAction,
  applyAction,
  triggerLabel,
  dialogTitle,
  dialogDescription,
  scopeDescription,
  doneTitle,
  doneDescription,
  doneActionLabel,
  onDone,
}: SetupIntegrationProps) {
  const [open, setOpen] = useState(false);
  const [phase, setPhase] = useState<'idle' | 'previewing' | 'ready' | 'applying' | 'done' | 'failed'>('idle');
  const [preview, setPreview] = useState('');
  const [approval, setApproval] = useState<ActionResult['preview']>();
  const [failure, setFailure] = useState('');
  const [failureDetails, setFailureDetails] = useState('');

  useEffect(() => {
    if (!approval) return undefined;
    const timeout = window.setTimeout(() => {
      setApproval(undefined);
      setPhase((current) => current === 'ready' ? 'failed' : current);
      setFailure(t("预览已过期，请重新生成预览。"));
      setFailureDetails('');
    }, Math.max(0, approval.expiresAt - Date.now()));
    return () => window.clearTimeout(timeout);
  }, [approval]);

  async function previewInstall() {
    setOpen(true);
    setPhase('previewing');
    setFailure('');
    setFailureDetails('');
    setApproval(undefined);
    try {
      const result = await runAction(previewAction, client);
      if (!result.preview) throw new Error(t("预览没有返回授权凭据，请重新生成预览。"));
      setPreview(result.output);
      setApproval(result.preview);
      setPhase('ready');
    } catch (error) {
      setFailure(t('setup.recovery.message'));
      setFailureDetails(error instanceof Error ? error.message : String(error));
      setPhase('failed');
    }
  }

  async function applyInstall() {
    if (!approval || approval.expiresAt <= Date.now()) {
      setApproval(undefined);
      setFailure(t("预览已过期，请重新生成预览。"));
      setFailureDetails('');
      setPhase('failed');
      return;
    }
    setPhase('applying');
    setFailure('');
    setFailureDetails('');
    try {
      const result = await runAction(applyAction, client, true, approval.id);
      setPreview(result.output);
      setApproval(undefined);
      setPhase('done');
    } catch (error) {
      setFailure(t('setup.recovery.message'));
      setFailureDetails(error instanceof Error ? error.message : String(error));
      setPhase('failed');
    }
  }

  if (!available) return null;
  const busy = phase === 'previewing' || phase === 'applying';
  return <>
    <Button size="sm" variant="outline" disabled={busy} onClick={() => void previewInstall()}>
      {triggerLabel}
    </Button>
    <Modal
      open={open}
      title={dialogTitle}
      description={dialogDescription}
      onOpenChange={(next) => { if (!next && !busy) setOpen(false); }}
      wide
    >
      <div className="space-y-4">
        {phase === 'previewing' && <p role="status" className="text-sm text-rex-text-muted">{t("正在生成安装预览…")}</p>}
        {preview && phase !== 'done' && <pre className="max-h-72 overflow-auto whitespace-pre-wrap break-all rounded-rex-md border border-rex-border bg-rex-recessed p-3 font-rex-mono text-xs">{preview}</pre>}
        {failure && <RecoveryNotice
          title={t('setup.recovery.title')}
          message={failure}
          details={failureDetails}
          onRetry={() => void previewInstall()}
        />}
        {phase === 'done' ? (
          <div role="status" className="rounded-rex-md border border-rex-green/40 bg-rex-green/5 p-4">
            <p className="text-sm font-semibold text-rex-text-body">{doneTitle}</p>
            <p className="mt-1 text-xs leading-6 text-rex-text-muted">{doneDescription}</p>
          </div>
        ) : <p className="text-xs leading-6 text-rex-text-muted">{scopeDescription}</p>}
        {preview && phase === 'done' && (
          <details className="text-xs text-rex-text-muted">
            <summary className="cursor-pointer">{t('查看写入详情')}</summary>
            <pre className="mt-2 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded-rex-md border border-rex-border bg-rex-recessed p-3 font-rex-mono text-[11px]">{preview}</pre>
          </details>
        )}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" disabled={busy} onClick={() => setOpen(false)}>{phase === 'done' ? t("关闭") : t("取消")}</Button>
          {phase === 'done' ? <Button onClick={() => { setOpen(false); onDone?.(); }}>{doneActionLabel}</Button> :
            <Button disabled={busy || phase !== 'ready' || !approval || approval.expiresAt <= Date.now()} onClick={() => void applyInstall()}>
              {phase === 'applying' ? t("正在安装…") : t("确认并安装")}
            </Button>}
        </div>
      </div>
    </Modal>
  </>;
}

export function ClientIntegration({ client, available, onDone }: { client: string; available: boolean; onDone?: () => void }) {
  return <SetupIntegration
    available={available}
    client={client}
    previewAction="client.setup.preview"
    applyAction="client.setup.apply"
    triggerLabel={t("一键注入 AIOS")}
    dialogTitle={t("把 AIOS 注入 {value0}", { value0: client })}
    dialogDescription={t("AIOS 会把上下文、Skills、Native 和 Agents 一次接入这个客户端。先查看只读预览，再确认写入。")}
    scopeDescription={t("本次只修改当前客户端的 AIOS 接入文件，不会写入其他客户端，也不会自动启动网关。")}
    doneTitle={t('setup.completed.client.title')}
    doneDescription={t('setup.completed.client.message')}
    doneActionLabel={t('setup.completed.client.action')}
    onDone={onDone}
  />;
}

export function RuntimeIntegration({ onDone }: { onDone?: () => void }) {
  return <SetupIntegration
    available
    previewAction="runtime.setup.preview"
    applyAction="runtime.setup.apply"
    triggerLabel={t("预览并安装 AIOS 运行时")}
    dialogTitle={t("安装 AIOS 运行时")}
    dialogDescription={t("先查看 Shell runtime 和 privacy guard 的只读预览，再授权写入用户目录。")}
    scopeDescription={t("确认后只写入 Shell runtime 和 privacy guard 所需的用户 shell 配置与运行时目录，不会注入客户端上下文、Skill 或 MCP。")}
    doneTitle={t('setup.completed.runtime.title')}
    doneDescription={t('setup.completed.runtime.message')}
    doneActionLabel={t('setup.completed.runtime.action')}
    onDone={onDone}
  />;
}
