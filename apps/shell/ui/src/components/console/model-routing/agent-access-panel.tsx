'use client';

import { acceptsAuto } from '../../../lib/gateway-setup-guide.mjs';
import { t } from '../../../i18n/t.mjs';
// 总览页「接入客户端」：照 magpie 的 Agent 列表——一行一个客户端，图标 / 版本 / 更新 / AIOS 模型 ID
// 全部内联；接入由程序就地写全局配置（父组件的确认门 + /api/model-routing/gateway）。
// 手动接入说明归接入手册，不在列表里摊开 API 表单。
import { useState } from 'react';
import { Check, Copy } from 'lucide-react';

import { clientLabel, NON_CLIENT_HOSTS } from '../../../lib/console-facts';
import type { NavId } from '../../../lib/console-navigation';
import { Badge, Button, InlineFeedback, Panel, Select, SmallTitle, type Feedback } from '../console-ui';
import { ClientUpdateDialog, type UpdatePreview } from '../clients/client-update-dialog';
import { ClientLogo } from '../clients/client-logo';
import { installationSummary } from '../clients/client-management-model.mjs';
import { useClientManagement, type ClientInstallation } from '../clients/use-client-management';
import { RecoveryNotice } from '../recovery-notice';

// 与 CLI 的 CONNECT_CLIENTS 一致：全部客户端都支持就地接入（选模型即写入全局配置）。
const CONNECTABLE = new Set(['claude', 'codex', 'pi', 'opencode', 'zcode', 'qoder', 'gemini', 'hermes', 'grok', 'workbuddy']);
// magpie 里「选模型」就是接入；这里用一个显式选项表达断开并还原。
const DISCONNECT_VALUE = '__disconnect__';

interface AccessClient {
  client: string;
  connected: boolean;
  launch?: string;
}
interface AccessGateway {
  url?: string;
  port: number;
  running: boolean;
  ready?: boolean;
  defaultRouteReady?: boolean;
  clientRoutes?: Record<string, boolean>;
  configuredRevision?: string | null;
  clients?: AccessClient[];
}

export function AgentAccessPanel({
  status, canConnect, busy, error, feedback, onConnect, onDisconnect, onNavigate, onRetry,
}: {
  status: AccessGateway | null;
  canConnect: boolean;
  busy: boolean;
  error: string;
  feedback: Feedback | null;
  onConnect: (client: string, target: string) => void;
  onDisconnect: (client: string) => void;
  onNavigate: (view: NavId) => void;
  onRetry: () => void;
}) {
  const state = useClientManagement();
  const currentCatalog = state.targetRevision === status?.configuredRevision;
  const canSelect = canConnect && currentCatalog && !state.loading && !error;
  const [copied, setCopied] = useState('');
  const [update, setUpdate] = useState<UpdatePreview | null>(null);
  const [failure, setFailure] = useState('');

  const connectedCount = status?.clients?.filter((item) => item.connected).length || 0;
  const installedCount = state.installations.filter((client) => client.installed === true).length;
  const needsAgentInstall = !state.loading && Object.keys(state.errors).length === 0 && installedCount === 0;
  // 清单是本机事实：三个可接入客户端固定占位（避免逐个读取返回时列表跳动），
  // 再并入安装清单与网关已知客户端里的其它 agent，全部列出。
  const ids = [...new Set([
    ...CONNECTABLE,
    ...state.installations.map((client) => client.id),
    ...(status?.clients || []).map((client) => client.client),
  ])].filter((id) => !NON_CLIENT_HOSTS.has(id));

  async function copy(text: string, key: string) {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(key);
      window.setTimeout(() => setCopied((current) => (current === key ? '' : current)), 1500);
    } catch {
      setFailure(t("复制失败：请手动选中内容复制。"));
    }
  }

  async function previewUpdate(client: ClientInstallation) {
    setFailure('');
    try {
      const result = await state.act('/api/clients', { action: 'preview-update', client: client.id });
      if (!result.preview || result.preview.client !== client.id) throw new Error(t("更新预览与所选客户端不一致。"));
      setUpdate({ ...result.preview, client });
    } catch (err) {
      setFailure(err instanceof Error ? err.message : String(err));
    }
  }

  return (
    <Panel className="min-w-0 p-6">
      <SmallTitle action={<Badge className="w-32 justify-center" tone="neutral">{status ? t("已接入 {connectedCount} · {value1} 个客户端", { connectedCount: connectedCount, value1: ids.length }) : t("读取接入状态…")}</Badge>}>
        
        {t("接入客户端")}
      </SmallTitle>
      <p className="text-xs leading-6 text-rex-text-muted">{t("选择客户端和目标，确认后才会修改配置")}</p>
      {/* 固定高度：异步读取逐个返回时，下面列表/折叠区不因提示文案增减而跳动。 */}
      <div className="mt-1 min-h-12 text-xs leading-5">
        {error ? <RecoveryNotice
            title={t('recovery.gatewayStatus.title')}
            message={t('recovery.gatewayStatus.message')}
            details={error}
            onRetry={onRetry}
          />
          : failure ? <RecoveryNotice
            title={t('recovery.gatewayAction.title')}
            message={t('recovery.gatewayAction.message')}
            details={failure}
            onRetry={() => void state.reload()}
          />
            : Object.keys(state.errors).length > 0
              ? <RecoveryNotice
                title={t('recovery.clientStatus.title')}
                message={t('recovery.clientStatus.message')}
                details={Object.values(state.errors).join('；')}
                onRetry={() => void state.reload()}
              />
              : <InlineFeedback feedback={feedback} idle={needsAgentInstall
                ? t("先安装一个支持的 Agent，再刷新客户端状态，接入候选才会可用。")
                : canConnect ? status?.defaultRouteReady === false ? t("没有全局默认模型。可选固定目标，或先设置默认分配。") : t("接入前自动备份客户端原配置，断开时可还原。") : t("先让运行中的网关加载就绪的模型路由，再接入客户端；已接入的仍可断开还原。")} />}
      </div>

      <ul className="mt-3 divide-y divide-rex-border rounded-rex-md border border-rex-border">
        {ids.map((id) => {
          const item = status?.clients?.find((entry) => entry.client === id);
          const installed = state.installations.find((client) => client.id === id);
          const label = clientLabel(id);
          const connected = item?.connected === true;
          const current = item && 'target' in item ? String((item as { target?: string | null }).target || 'auto') : 'auto';
          const targets = canSelect
            ? state.targets.filter(option => option.value !== 'auto' || acceptsAuto(status, id))
            : [];
          const clientOptions = [...targets];
          if (connected) {
            if (!clientOptions.some(option => option.value === current)) {
              const known = state.targets.find(option => option.value === current);
              clientOptions.unshift(known ?? { value: current, label: t("{target} · 当前引用未在目录中", { target: current }) });
            }
            clientOptions.push({ value: DISCONNECT_VALUE, label: t("断开并还原配置") });
          } else {
            clientOptions.unshift({ value: '', label: canSelect ? t("选择模型接入") : t("未接入") });
          }
          // 选模型接入需要网关就绪且无刷新错误；断开（已接入）不依赖目录版本或刷新成功。
          const disabled = busy || state.busy || !item || (!connected && !canSelect);
          return (
            <li key={id} className="grid min-w-0 items-center gap-x-3 gap-y-2 p-3 sm:grid-cols-[minmax(0,1fr)_minmax(0,1.35fr)]">
              {/* 照 AgentOverview 的一行式：左侧身份块，右侧事实/操作块；不在行内换行堆三行。 */}
              <div className="flex min-w-0 items-center gap-3">
                <ClientLogo id={id} />
                <div className="min-w-0">
                  <p className="truncate text-xs font-medium">{label.name}<span className="ml-2 font-normal text-rex-text-muted">{id}</span></p>
                  <p className="flex min-w-0 items-center gap-2 text-[11px] text-rex-text-muted">
                    <span className="truncate">{installed ? installationSummary(installed) : t("未检测到程序")}</span>
                    <Button className="shrink-0 px-1.5" size="sm" variant="ghost" disabled={state.busy || !installed} onClick={() => installed && void previewUpdate(installed)}>{t("更新")}</Button>
                  </p>
                </div>
              </div>
              <div className="flex min-w-0 items-center gap-2">
                <div className="min-w-0 flex-1">
                  <Select
                    aria-label={t("{value0} 接入模型", { value0: label.name })}
                    value={connected ? current : ''}
                    onValueChange={(value) => {
                      if (!value) return;
                      if (value === DISCONNECT_VALUE) {
                        if (connected) onDisconnect(id);
                        return;
                      }
                      onConnect(id, value);
                    }}
                    options={clientOptions}
                    disabled={disabled}
                  />
                </div>
                <button
                  type="button"
                  role="switch"
                  aria-label={t("{value0} 接入网关", { value0: label.name })}
                  aria-checked={connected}
                  title={connected ? t("已接入 · 点击断开并还原") : t("未接入 · 点击接入（写入全局配置）")}
                  disabled={disabled || (!connected && !acceptsAuto(status, id))}
                  onClick={() => connected ? onDisconnect(id) : onConnect(id, 'auto')}
                  className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rex-cyan disabled:opacity-40 ${connected ? 'bg-rex-cyan' : 'bg-rex-border'}`}
                >
                  <span aria-hidden="true" className={`h-5 w-5 rounded-full bg-rex-bg transition-transform motion-reduce:transition-none ${connected ? 'translate-x-5' : 'translate-x-0.5'}`} />
                </button>
              </div>
            </li>
          );
        })}
      </ul>

      <div className="mt-3 flex flex-wrap items-center gap-3 text-[11px] text-rex-text-muted">
        <Button size="sm" variant="outline" disabled={state.loading || state.busy} onClick={() => void state.reload()}>{t("刷新客户端状态")}</Button>
        {needsAgentInstall && <Button size="sm" variant="outline" onClick={() => onNavigate('tools')}>{t("去安装 Agent")}</Button>}
        <button type="button" className="underline underline-offset-2" onClick={() => onNavigate('tools')}>{t("完整配置与恢复记录")}</button>
      </div>

      <p className="mt-4 text-[11px] leading-5 text-rex-text-muted">
        
        {t("接入由程序写入客户端全局配置并备份原值；手动接入步骤见接入手册。")}
      </p>

      <details className="group mt-3 text-[11px] leading-5 text-rex-text-muted">
        <summary className="cursor-pointer select-none">{t("手动接入（隔离模式，不碰真实配置）")}</summary>
        <p className="mt-2">{t("不想改真实配置时，用")} <code className="rounded bg-rex-panel px-1 py-0.5">aios model-router connect --isolated --port {status?.port ?? '<port>'}</code>  {t("生成隔离工件，再按下列命令启动客户端；还原用")} <code className="rounded bg-rex-panel px-1 py-0.5">aios model-router disconnect</code>。</p>
        <div className="mt-2 space-y-2">
          {(status?.clients ?? []).map((item) => <CopyRow key={item.client} label={clientLabel(item.client).name} value={item.launch || ''} copied={copied === item.client} onCopy={() => void copy(item.launch || '', item.client)} />)}
        </div>
      </details>

      {update && <ClientUpdateDialog preview={update} busy={state.busy} onClose={() => setUpdate(null)} onConfirm={() => {
        const pending = update;
        void (async () => {
          try {
            const result = await state.act('/api/clients', { action: 'update', client: pending.client.id, expectedRevision: pending.revision, confirm: true });
            if (!result.ok) throw new Error(t("更新未完成"));
            await state.reload();
          } catch (err) {
            setFailure(err instanceof Error ? err.message : String(err));
          } finally {
            setUpdate(null);
          }
        })();
      }} />}
    </Panel>
  );
}

function CopyRow({ label, value, copied, onCopy }: { label: string; value: string; copied: boolean; onCopy: () => void }) {
  return (
    <div className="flex flex-wrap items-center gap-2">
      <span className="w-20 shrink-0 break-all">{label}</span>
      <code className="min-w-0 flex-1 overflow-x-auto rounded-none border border-[var(--rw-grid,var(--color-rex-border))] bg-[var(--rw-recessed,var(--color-rex-panel))] px-2.5 py-1.5 font-rex-mono text-[11px] whitespace-nowrap text-rex-text-body">{value || '—'}</code>
      <Button variant="ghost" size="icon" aria-label={copied ? t("已复制") : t("复制 {label}", { label: label })} onClick={onCopy}>
        {copied ? <Check size={15} className="text-rex-green" /> : <Copy size={15} />}
      </Button>
    </div>
  );
}
