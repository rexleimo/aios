'use client';

import { t } from '../../../i18n/t.mjs';
import { useMemo, useState } from 'react';
import { AlertTriangle, ArrowRight, Copy, Plug, Plus, ShieldCheck } from 'lucide-react';

import { clientLabel, landingTokenLabel, LANDING_TOKEN_EXPLANATION, type ConsoleFacts, type FactServiceRow } from '../../../lib/console-facts';
import { Badge, Button, Empty, Heading, Panel, SmallTitle } from '../console-ui';
import { McpWizard, type McpPreset } from '../flows/mcp-wizard';
import { SectionDetails } from '../../ui/section-shell';
import type { NavId } from '../../../lib/console-navigation';

const OWNERSHIP_LABELS: Record<string, string> = {
  owned: t("AIOS 登记并持有"),
  external: t("别人写的，AIOS 不覆盖"),
  conflict: t("同名但内容不一致"),
  'kept-differs': t("登记后被人工改过"),
  unknown: t("归属未记录"),
};

const CODE_MAP_NAME = 'code-review-graph';
const CODE_MAP_ENTRY = { command: 'uvx', args: [CODE_MAP_NAME, 'serve'] };
const CODE_MAP_CLIENTS = [
  { id: 'codex', label: t("Codex 桌面版"), file: '~/.codex/config.toml',
    snippet: `[mcp_servers.${CODE_MAP_NAME}]\ncommand = ${JSON.stringify(CODE_MAP_ENTRY.command)}\nargs = ${JSON.stringify(CODE_MAP_ENTRY.args)}`, },
  { id: 'antigravity', label: t("Antigravity（反重力）桌面版"), file: '~/.gemini/config/mcp_config.json',
    snippet: JSON.stringify({ mcpServers: { [CODE_MAP_NAME]: CODE_MAP_ENTRY } }, null, 2), },
] as const;

export function McpWorkspace({ facts, navigate }: { facts: ConsoleFacts; navigate?: (view: NavId, sub?: string) => void }) {
  const [open, setOpen] = useState(false);
  const [preset, setPreset] = useState<McpPreset | undefined>();
  const [presetError, setPresetError] = useState('');
  const [presetBusy, setPresetBusy] = useState(false);
  const [clientFilter, setClientFilter] = useState('all');
  const rows = facts.services.rows;
  const visible = useMemo(
    () => (clientFilter === 'all' ? rows : rows.filter((row) => row.clientId === clientFilter)),
    [rows, clientFilter],
  );
  const summary = facts.services.summary as Record<string, unknown> | null;
  const installed = facts.clients.filter((client) => client.agent.state === 'installed');
  // 落点状态的种类由数据决定，不写死四个卡片：今天没有 verified 落点时就不该出现一张绿卡。
  const landingTally = useMemo(() => {
    const tally = new Map<string, number>();
    for (const row of rows) tally.set(row.status, (tally.get(row.status) ?? 0) + 1);
    return [...tally.entries()].sort((left, right) => right[1] - left[1]);
  }, [rows]);

  async function addSearch() {
    setPresetBusy(true);
    setPresetError('');
    try {
      const response = await fetch('/api/mcp/presets', { cache: 'no-store' });
      const result = await response.json();
      if (!response.ok || !result.ok) throw new Error(result.error || t("搜索预设读取失败"));
      setPreset(result.preset);
      setOpen(true);
    } catch (error) {
      setPresetError(error instanceof Error ? error.message : String(error));
    } finally {
      setPresetBusy(false);
    }
  }

  return (
    <>
      <Heading
        eyebrow={t('console.eyebrow.mcp')}
        title={t('resources.mcp.heading')}
        description={t('resources.mcp.lead', { count: rows.length })}
        actions={
          <div className="flex flex-wrap gap-2"><Button variant="outline" onClick={() => void addSearch()} disabled={presetBusy || !facts.services.loaded || installed.length === 0}>
            {presetBusy ? t("读取搜索预设…") : t("添加 DeepSeek 搜索")}
          </Button><Button onClick={() => { setPreset(undefined); setOpen(true); }} disabled={!facts.services.loaded || installed.length === 0}>
            <Plus size={15} />
            
            {t("添加 MCP 服务")}
          </Button></div>
        }
      />
      {installed.length === 0 && (
        <Panel className="mb-6 border-rex-orange/40 p-4 text-xs leading-6 text-rex-text-muted">
          <p>{facts.degraded.some((entry) => entry.item === 'clients')
            ? t("Agent 检测失败，MCP 写入入口已暂停。先打开 Agent 客户端页刷新状态，仍失败时检查 PATH 和客户端权限。")
            : t("本机未检测到可用 Agent。先安装一个支持的 Agent，回来刷新后才会出现 MCP 安装候选。")}</p>
          {navigate && <Button size="sm" variant="outline" className="mt-3" onClick={() => navigate('tools')}>
            {t("去安装 Agent")} <ArrowRight size={13} />
          </Button>}
        </Panel>
      )}
      {presetError && <p role="alert" className="mb-4 text-xs text-rex-danger">{presetError}</p>}
      {!facts.services.loaded ? (
        <Panel className="mb-6 border-rex-danger/40 p-5">
          <SmallTitle action={<Badge tone="danger">{t("读取失败")}</Badge>}>{t("服务清单没读到")}</SmallTitle>
          <p className="text-xs leading-6 text-rex-text-muted">
            {facts.services.error ?? t("能力进程没有返回可读的清单。")}
          </p>
        </Panel>
      ) : (
        <div className="mb-6 flex flex-wrap items-center gap-x-5 gap-y-2 border-y border-rex-border py-3 text-xs">
          <SummaryItem label={t("服务配置实例")} value={String(rows.length)} />
          <SummaryItem label={t("落点")} value={String(summary?.landings ?? 0)} />
          <SummaryItem label={t("归属：AIOS 持有 / 外部")} value={`${String(summary?.owned ?? 0)} / ${String(summary?.external ?? 0)}`} />
          <SummaryItem label={t("落点已验证")} value={`${String(summary?.landingVerified ?? 0)} / ${String(summary?.landings ?? 0)}`} warn={Number(summary?.landingError ?? 0) > 0} />
        </div>
      )}
      <Panel className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b border-rex-border px-5 py-3">
          <h2 className="text-sm font-semibold">{t("服务清单")}</h2>
          <div className="ml-auto flex flex-wrap gap-1">
            <FilterChip label={t("全部 {value0}", { value0: rows.length })} active={clientFilter === 'all'} onClick={() => setClientFilter('all')} />
            {installed.map((client) => (
              <FilterChip
                key={client.clientId}
                label={`${clientLabel(client.clientId).name} ${client.services}`}
                active={clientFilter === client.clientId}
                onClick={() => setClientFilter(client.clientId)}
              />
            ))}
          </div>
        </div>
        {visible.length === 0 ? (
          <Empty icon={Plug} title={t("这台机器上没有 MCP 服务配置")}>
            <p>
              {clientFilter === 'all'
                ? t("已声明支持的客户端在本机没有服务落点。在任意客户端里配置一个 MCP 服务后，回来重新采集。")
                : t("这个客户端的落点里没有服务条目。")}
            </p>
          </Empty>
        ) : (
          <div className="max-h-[560px] overflow-y-auto">
            <div className="hidden grid-cols-[minmax(0,1.2fr)_110px_90px_minmax(0,1fr)_130px] gap-3 border-b border-rex-border bg-rex-panel/40 px-5 py-2.5 text-[11px] text-rex-text-muted lg:grid">
              <span>{t("服务")}</span>
              <span>{t("客户端")}</span>
              <span>{t("范围")}</span>
              <span>{t("归属 / 配置落点")}</span>
              <span className="text-right">{t("落点状态")}</span>
            </div>
            {visible.map((row) => (
              <ServiceRow key={row.id} row={row} />
            ))}
          </div>
        )}
      </Panel>
      <SectionDetails>
        <CodeMapGuide facts={facts} onInstall={(clientId) => {
          setPresetError('');
          setPreset({
            name: CODE_MAP_NAME,
            entry: CODE_MAP_ENTRY,
            requiredEnv: [],
            description: t("Code Map 通过本机 uvx 启动。确认写入后，在桌面客户端重新加载 MCP 配置。"),
            landing: { clientId, scope: 'home' },
          });
          setOpen(true);
        }} />
        {landingTally.length > 0 && (
          <div className="mt-5 border-t border-rex-border pt-4">
            <SmallTitle>{t("落点状态分别是什么意思")}</SmallTitle>
            <ul className="grid gap-2 text-xs leading-5 text-rex-text-muted sm:grid-cols-2">
              {landingTally.map(([token, count]) => (
                <li key={token} className="flex items-start gap-2">
                  <Badge tone={landingTokenLabel(token).tone}>{landingTokenLabel(token).label} × {count}</Badge>
                  <span>{LANDING_TOKEN_EXPLANATION[token] ?? t("这个状态的含义尚未登记，不编造解释。")}</span>
                </li>
              ))}
            </ul>
            <p className="mt-3 flex items-start gap-2 text-[11px] leading-5 text-rex-text-muted">
              <ShieldCheck size={14} className="mt-0.5 shrink-0" />
              {t("这里显示配置文件的读取结果。确认后才会写入配置，服务能否连通可在客户端重新加载后查看。")}
            </p>
          </div>
        )}
      </SectionDetails>
      {facts.degraded.length > 0 && (
        <p className="mt-4 flex items-start gap-2 text-[11px] leading-5 text-rex-danger">
          <AlertTriangle size={14} className="mt-0.5 shrink-0" />
          
          {t("本次采集有")} {facts.degraded.length}  {t("项没读到：")}
          {facts.degraded.map((entry) => `${entry.item}（${entry.error}）`).join('；')}
        </p>
      )}
      {open && <McpWizard facts={facts} preset={preset} onClose={() => setOpen(false)} onDone={() => setOpen(false)} />}
    </>
  );
}

function CodeMapGuide({ facts, onInstall }: { facts: ConsoleFacts; onInstall: (clientId: string) => void }) {
  const [copyFeedback, setCopyFeedback] = useState('');

  async function copy(snippet: string) {
    try {
      await navigator.clipboard.writeText(snippet);
      setCopyFeedback(t("配置已复制"));
    } catch {
      setCopyFeedback(t("剪贴板不可用，请选中下方配置并复制。"));
    }
  }

  return (
    <Panel className="mb-6 p-5">
      <h2 className="text-sm font-semibold">{t("Code Map 快速上手")}</h2>
      <p className="mt-2 text-xs leading-6 text-rex-text-muted">
        {t("Code Map 是本机的代码图 MCP。排查调用者、找相关测试或评估多文件改动时，可以请客户端先查代码图。")}{' '}
        {t("在运行看板和客户端的同一台电脑安装 uv（含 uvx），然后选择桌面客户端，预览并确认写入。")}{' '}
        <a className="underline underline-offset-2" href="https://docs.astral.sh/uv/getting-started/installation/" target="_blank" rel="noreferrer">
          {t("uv 安装指南")}
        </a>
      </p>
      <div className="mt-3 flex flex-wrap gap-2">
        {CODE_MAP_CLIENTS.map((client) => {
          const clientFact = facts.clients.find((item) => item.clientId === client.id);
          const landing = clientFact?.scopes.find((scope) => scope.scope === 'home');
          const configured = facts.services.rows.some((row) => row.clientId === client.id && row.scope === 'home' && row.name === CODE_MAP_NAME);
          return (
            <Button key={client.id} variant="outline" disabled={configured || clientFact?.agent.state !== 'installed' || !facts.services.loaded || !landing?.writable || landing.status === 'error'} onClick={() => onInstall(client.id)}>
              {configured ? t("{client} 已有配置", { client: client.label }) : t("配置 {client}", { client: client.label })}
            </Button>
          );
        })}
      </div>
      <p className="mt-3 text-xs leading-5 text-rex-text-muted">
        {t("写入后重新加载客户端的 MCP 配置或重启客户端。打开目标仓库，可以试问「用 Code Map 查这个函数的调用者和相关测试」。若项目还没有索引，在项目终端运行")} <code>uvx code-review-graph build</code>。
      </p>
      <details className="mt-4 border-t border-rex-border pt-3">
        <summary className="cursor-pointer text-xs font-medium">{t("手动配置")}</summary>
        <p className="mt-3 text-xs leading-5 text-rex-text-muted">
          {t("看板无法写入时，在客户端电脑上复制对应配置。Codex 将 TOML 段追加到配置文件。Antigravity 在 Plugins → Installed → MCP Servers 中可复制配置文件路径，把下方条目合并到现有 mcpServers 对象。配置里已有同名服务时，先核对现有条目。")}
        </p>
        <div className="mt-3 grid gap-4 lg:grid-cols-2">
          {CODE_MAP_CLIENTS.map((client) => (
            <section key={client.id} className="min-w-0">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <h3 className="text-xs font-medium">{client.label}</h3>
                <Button variant="outline" aria-label={t("复制 {client} 配置", { client: client.label })} onClick={() => void copy(client.snippet)}>
                  <Copy size={14} aria-hidden="true" />{t("复制配置")}
                </Button>
              </div>
              <code className="mt-2 block break-all text-[11px] text-rex-text-muted">{client.file}</code>
              <pre className="mt-2 overflow-x-auto rounded-rex-md border border-rex-border p-3 text-xs"><code>{client.snippet}</code></pre>
            </section>
          ))}
        </div>
        <p role="status" className="mt-2 text-xs text-rex-text-muted">{copyFeedback}</p>
      </details>
    </Panel>
  );
}

function ServiceRow({ row }: { row: FactServiceRow }) {
  const landing = landingTokenLabel(row.status);
  return (
    <div className="grid items-start gap-3 border-b border-rex-border p-4 text-xs last:border-0 lg:grid-cols-[minmax(0,1.2fr)_110px_90px_minmax(0,1fr)_130px]">
      <div className="min-w-0">
        <p className="truncate font-medium text-rex-text-body">{row.name}</p>
        <p className="mt-1 text-[10px] text-rex-text-muted">{row.fields.join(' · ') || t("字段未记录")}</p>
      </div>
      <span className="truncate">{clientLabel(row.clientId).name}</span>
      <span className="text-rex-text-muted">{row.scope}</span>
      <div className="min-w-0">
        <p className="text-rex-text-muted">{OWNERSHIP_LABELS[row.ownership] ?? row.ownership}</p>
        <p className="mt-1 break-all font-rex-mono text-[10px] text-rex-text-muted">{row.file}</p>
      </div>
      <div className="lg:text-right">
        <Badge tone={landing.tone}>{landing.label}</Badge>
        {row.statusReason && <p className="mt-1 text-[10px] leading-4 text-rex-text-muted">{row.statusReason}</p>}
      </div>
    </div>
  );
}

function SummaryItem({ label, value, warn = false }: { label: string; value: string; warn?: boolean }) {
  return (
    <span className="inline-flex items-center gap-1.5"><span className="text-rex-text-muted">{label}</span><strong className={warn ? 'text-rex-orange' : 'text-rex-text'}>{value}</strong></span>
  );
}

function FilterChip({ label, active, onClick }: { label: string; active: boolean; onClick: () => void }) {
  return (
    <button
      onClick={onClick}
      aria-pressed={active}
      className={`rounded-none border px-2.5 py-1 text-[11px] focus-visible:outline-2 focus-visible:outline-rex-cyan ${active ? 'border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-bold text-[var(--rw-selection-ink,var(--color-rex-text))]' : 'border-transparent text-rex-text-muted hover:border-[var(--rw-grid,var(--color-rex-border))] hover:bg-[var(--rw-recessed,var(--color-rex-panel))] hover:text-rex-text'}`}
    >
      {label}
    </button>
  );
}
