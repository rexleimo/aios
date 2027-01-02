'use client';

import { t } from '../../../i18n/t.mjs';
import { useState } from 'react';
import { ChevronDown, GripVertical, Sparkles } from 'lucide-react';
import { clientLabel, landingTokenLabel, NON_CLIENT_HOSTS, type ConsoleFacts } from '../../../lib/console-facts';
import { Badge, Button, Modal, Panel, Select } from '../console-ui';
import { ClientUpdateDialog, type UpdatePreview } from './client-update-dialog';
import { useClientManagement, type ClientConnection, type ClientInstallation } from './use-client-management';
import { connectionMutationBlocked, connectionSummary, installationSummary, updatePreviewSupported } from './client-management-model.mjs';
import { AgentProfiles } from './agent-profiles.tsx';
import { ClientLogo } from './client-logo';
import { SectionHeader } from '../../ui/section-shell';
import { ClientIntegration, RuntimeIntegration } from './client-integration';

const CONNECTABLE = new Set(['claude', 'codex', 'pi']);
const sourceLabel = (source: ClientInstallation['source']) => typeof source === 'string' ? source : source?.label || source?.kind || t("来源未知");

export function ClientManagement({ facts, onDetails }: { facts: ConsoleFacts; onDetails: (id: string) => void }) {
  const state = useClientManagement();
  const [selected, setSelected] = useState<Record<string, string>>({});
  const [expanded, setExpanded] = useState<string | null>(null);
  const [showRest, setShowRest] = useState(false);
  const [notice, setNotice] = useState('');
  const [failure, setFailure] = useState('');
  const [update, setUpdate] = useState<UpdatePreview | null>(null);
  const [connection, setConnection] = useState<{ id: string; connected: boolean; target: string; port: number; revision: string | null } | null>(null);
  const [injectionClient, setInjectionClient] = useState('');
  // The console facts carry the single executable-inventory verdict. Do not add
  // clients from a second response here, since stale config must not create a
  // writable candidate when executable detection is missing or failed.
  const ids = facts.clients.map(c => c.clientId).filter(id => !NON_CLIENT_HOSTS.has(id));
  const run = (operation: () => Promise<void>) => {
    setFailure(''); setNotice('');
    return operation().catch((error: unknown) => setFailure(error instanceof Error ? error.message : String(error)));
  };
  const previewUpdate = (client: ClientInstallation) => run(async () => {
    const result = await state.act('/api/clients', { action: 'preview-update', client: client.id });
    if (!result.preview || result.preview.client !== client.id) throw new Error(t("更新预览与所选客户端不一致。"));
    setUpdate({ ...result.preview, client });
  });

  const upgradable = state.installations.filter(c => c.update?.supported === true);
  const detectedIds = ids.filter(id => {
    const fact = facts.clients.find(c => c.clientId === id);
    return fact?.agent.state === 'installed';
  });
  const rest = ids.filter(id => !detectedIds.includes(id));
  const visibleIds = showRest ? ids : detectedIds;
  const selectedInjectionClient = detectedIds.includes(injectionClient) ? injectionClient : detectedIds[0] ?? '';

  const renderRow = (id: string) => {
    const fact = facts.clients.find(c => c.clientId === id);
    const installed = state.installations.find(c => c.id === id);
    const gateway = state.gateway?.clients?.find(c => c.client === id) as ClientConnection | undefined;
    const agentState = fact?.agent.state ?? 'unknown';
    const agentDetected = agentState === 'installed';
    const connected = gateway?.connected === true;
    const current = gateway?.target || gateway?.defaultTarget || 'auto';
    const target = selected[id] ?? current;
    const supported = CONNECTABLE.has(id);
    const unsafeConnection = connectionMutationBlocked(gateway);
    const options = [...state.targets];
    const native = gateway?.capabilities?.native;
    const nativeSupported = native === true || typeof native === 'object' && native.supported === true;
    const nativeReason = typeof native === 'object' ? native.reason : gateway?.capabilities?.nativeReason;
    if (nativeSupported) options.unshift({ value: 'native', label: t("客户端自行选择 · 不固定目标") });
    if (target && !options.some(o => o.value === target)) options.push({ value: target, label: t("{target} · 当前引用未在目录中", { target: target }) });
    const isOpen = expanded === id;
    const currentLabel = options.find(o => o.value === current)?.label || current;
    const version = installed?.version || (installed?.installed === true ? t("版本未读到") : '');
    const statusText = agentState === 'unknown'
      ? t("检测失败 · 暂不允许写入，{value0}", { value0: fact?.agent.reason || t("安装状态未验证（读取异常，不代表未安装）") })
      : agentState === 'missing'
        ? t("未检测到程序 · 配置仅作参考，不会触发写入")
        : connected
      ? t("已接入 · {currentLabel}{value1}", { currentLabel: currentLabel, value1: nativeSupported ? t(" · 客户端自带模型列表") : '' })
      : (installed?.installed === true ? t("未接入 · 用 {value0} 自己的设置", { value0: clientLabel(id).name }) : t("未接入 · 本机未检测到程序"));

    const applyTarget = (value: string) => {
      setSelected(prev => ({ ...prev, [id]: value }));
      if (state.gateway) setConnection({ id, connected, target: value, port: state.gateway.port, revision: state.targetRevision });
    };
    const switchButton = (
      <button type="button" role="switch" aria-label={t("{value0} 接入网关", { value0: clientLabel(id).name })} aria-checked={connected}
        disabled={state.loading || state.busy || !agentDetected || !supported || unsafeConnection || !state.gateway || !connected && (!state.gateway.running || !state.gateway.ready || !state.targetRevision)}
        onClick={(event) => { event.stopPropagation(); if (state.gateway) setConnection({ id, connected, target, port: state.gateway.port, revision: state.targetRevision }); }}
        className={`relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-rex-cyan disabled:opacity-40 ${connected ? 'bg-rex-cyan' : 'bg-rex-border'}`}>
        <span aria-hidden="true" className={`h-5 w-5 rounded-full bg-rex-bg transition-transform motion-reduce:transition-none ${connected ? 'translate-x-5' : 'translate-x-0.5'}`} />
      </button>
    );

    return <div key={id} className="min-w-0">
      <div className="flex w-full min-w-0 items-center gap-3 px-4 py-3 sm:px-5">
        <button type="button" aria-label={t("{value0} 详情", { value0: clientLabel(id).name })} aria-expanded={isOpen} onClick={() => setExpanded(isOpen ? null : id)} className="flex min-w-0 flex-1 items-center gap-3 text-left focus-visible:outline-2 focus-visible:outline-rex-cyan">
          {isOpen ? <GripVertical size={14} className="shrink-0 text-rex-text-muted" /> : <ClientLogo id={id} />}
          <span className="min-w-0 flex-1">
            <span className="flex items-center gap-2"><span className="truncate text-sm font-medium">{clientLabel(id).name}</span>{version && <span className="text-[11px] text-rex-text-muted">{version}</span>}{installed?.update?.supported === true && <Badge tone="warn">{t("有新版本")}</Badge>}</span>
            <span className="block truncate text-[11px] text-rex-text-muted">{statusText}</span>
          </span>
        </button>
        <div className="hidden w-56 shrink-0 sm:block" onClick={e => e.stopPropagation()}>
          <Select aria-label={t("{value0} 模型", { value0: clientLabel(id).name })} value={target} onValueChange={applyTarget} options={options} disabled={state.loading || state.busy || !agentDetected || state.targets.length === 0} />
        </div>
        {connected ? <Badge tone="ok">{t("已接入")}</Badge> : <Badge tone="neutral">{t("未接入")}</Badge>}
        {switchButton}
        <button type="button" aria-label={t("{value0} {value1}详情", { value0: clientLabel(id).name, value1: isOpen ? t("收起") : t("展开") })} onClick={() => setExpanded(isOpen ? null : id)} className="shrink-0 rounded p-1 focus-visible:outline-2 focus-visible:outline-rex-cyan"><ChevronDown size={16} className={`text-rex-text-muted transition-transform duration-150 motion-reduce:transition-none ${isOpen ? 'rotate-180' : ''}`} /></button>
      </div>

      <div hidden={!isOpen} className="px-4 pb-4 sm:px-5">
        <div className="mb-3 sm:hidden" onClick={e => e.stopPropagation()}>
          <Select aria-label={t("{value0} 默认目标", { value0: clientLabel(id).name })} value={target} onValueChange={value => setSelected(prev => ({ ...prev, [id]: value }))} options={options} disabled={!agentDetected || !supported || state.loading || state.busy || state.targets.length === 0} />
        </div>
        <dl className="grid min-w-0 gap-x-5 gap-y-3 text-xs sm:grid-cols-[auto_minmax(0,1fr)]">
          <dt className="text-rex-text-muted">{t("默认目标")}</dt>
          <dd className="min-w-0 space-y-2">
            <span className="break-all">{currentLabel}</span>
            <p className="leading-6 text-rex-text-muted">{nativeSupported ? t("客户端自行选择保留接入，只清除固定目标，与断开还原不同。") : nativeReason || t("选模型即写入客户端配置；Auto 使用模型分配。")}</p>
            {connected && target !== current && <Button size="sm" variant="outline" disabled={state.loading || state.busy || unsafeConnection || !state.gateway?.ready || !state.targetRevision} onClick={() => state.gateway && setConnection({ id, connected: false, target, port: state.gateway.port, revision: state.targetRevision })}>{t("应用默认目标")}</Button>}
          </dd>
          <dt className="text-rex-text-muted">{t("程序安装 / 版本")}</dt>
          <dd className="break-all">{installed ? installationSummary(installed) : t("安装信息未读到")}{installed?.installed === true && <span className="ml-2"><Badge tone="neutral">{sourceLabel(installed.source)}</Badge></span>}{installed?.executable && <p className="mt-1 font-rex-mono text-[11px] text-rex-text-muted">{installed.executable.path}{installed.executable.realPath !== installed.executable.path ? ` → ${installed.executable.realPath}` : ''}</p>}</dd>
          <dt className="text-rex-text-muted">{t("网关连接")}</dt>
          <dd>{!supported ? t("此客户端尚无安全接入适配器") : connectionSummary(gateway)}{supported && unsafeConnection && <p className="mt-1 text-rex-danger">{t("请先检查配置及恢复记录，刷新后再操作；不会用未知状态覆盖现有配置。")}</p>}</dd>
          {gateway && <><dt className="text-rex-text-muted">{t("恢复记录")}</dt><dd>{({ available: t("有可用恢复记录"), pending: t("上次操作待恢复，请先检查"), none: t("无恢复记录"), unknown: t("恢复记录无法验证") } as Record<string, string>)[gateway.recovery?.status || 'unknown']}{gateway.ownership?.status === 'unowned' && t(" · 当前配置不由 AIOS 持有")}</dd></>}
          <dt className="text-rex-text-muted">{t("配置落点")}</dt>
          <dd className="break-all">{fact ? t("{value0} 个落点 · {value1} 个已发现文件", { value0: fact.scopes.length, value1: fact.configFiles.length }) : t("未读到配置落点")}<span className="ml-2 text-rex-text-muted">{t("配置存在不代表程序已安装")}</span></dd>
          {fact && fact.landingTokens.length > 0 && <><dt className="text-rex-text-muted">{t("落点验证")}</dt><dd><ul className="space-y-1">{fact.landingTokens.map(entry => <li key={entry.scope}>{entry.scope}：{landingTokenLabel(entry.token).label}</li>)}</ul></dd></>}
        </dl>
        <div className="mt-4 flex flex-wrap items-center gap-3 border-t border-rex-border pt-4">
          <Button size="sm" variant="outline" disabled={!fact} onClick={() => onDetails(id)}>{t("配置详情")}</Button>
          <ClientIntegration client={id} available={agentDetected} />
          <Button size="sm" variant="outline" disabled={state.busy || !agentDetected || !installed?.update?.supported} onClick={() => installed && void previewUpdate(installed)}>{t("预览客户端更新")}</Button>
          {connected && <Button size="sm" variant="danger" onClick={() => state.gateway && setConnection({ id, connected: true, target, port: state.gateway.port, revision: state.targetRevision })}>{t("断开并还原")}</Button>}
          {installed && !installed.update?.supported && <p className="min-w-0 text-[11px] leading-5 text-rex-text-muted">{installed.update?.reason || t("此安装来源尚无受支持的更新方式。")}</p>}
        </div>
      </div>
    </div>;
  };

  return <div className="space-y-5">
<SectionHeader eyebrow={t('console.eyebrow.clients')} title={t("Agent 客户端")} description={t("先把 AIOS 注入一个 Agent 客户端，再按需接入模型网关。选择客户端后点「一键注入 AIOS」，预览确认后才会写入。")} action={<Button variant="outline" disabled={state.loading || state.busy} onClick={() => void state.reload()}>{t("刷新客户端状态")}</Button>} />
    <Panel className="flex flex-wrap items-center justify-between gap-4 border-rex-cyan/40 bg-[linear-gradient(120deg,rgba(34,211,238,.12),transparent_60%),var(--color-rex-bg)] p-5">
      <div className="flex min-w-0 items-start gap-3">
        <Sparkles size={18} className="mt-0.5 shrink-0 text-rex-cyan" />
        <div className="min-w-0">
          <p className="font-semibold">{t("一键注入 AIOS")}</p>
          <p className="mt-1 max-w-2xl text-xs leading-6 text-rex-text-muted">{t("选择一个已安装的 Agent，AIOS 会一次写入 Skills、Native 和 Agents。点击后先生成只读预览，确认后才会修改客户端配置。")}</p>
        </div>
      </div>
      <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
        <Select
          aria-label={t("选择要注入 AIOS 的客户端")}
          value={selectedInjectionClient}
          onValueChange={setInjectionClient}
          options={detectedIds.map(id => ({ value: id, label: clientLabel(id).name }))}
          placeholder={t("先选择客户端")}
          disabled={state.loading || state.busy || detectedIds.length === 0}
          className="w-full sm:w-48"
        />
        {selectedInjectionClient
          ? <ClientIntegration key={selectedInjectionClient} client={selectedInjectionClient} available />
          : <Button disabled>{t("一键注入 AIOS")}</Button>}
      </div>
    </Panel>
    <Panel className="flex flex-wrap items-center justify-between gap-3 p-4 text-xs">
      <div className="min-w-0">
        <p className="font-medium text-rex-text-body">{t("安装 AIOS 运行时")}</p>
        <p className="mt-1 max-w-2xl leading-6 text-rex-text-muted">{t("Shell runtime 和 privacy guard 会写入用户目录，安装脚本只完成运行时与客户端检测。请先预览，再决定是否授权。")}</p>
      </div>
      <RuntimeIntegration />
    </Panel>
    {state.loading && <p role="status" className="text-xs text-rex-text-muted">{t("正在读取客户端安装、网关与模型目录…")}</p>}
    {Object.keys(state.errors).length > 0 && <Panel className="border-rex-orange/40 bg-rex-orange/5 p-4">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <p role="alert" className="text-sm font-semibold">{t("部分客户端状态未读到")}</p>
          <p className="mt-1 text-xs leading-6 text-rex-text-muted">{t("这不等于客户端未安装。先刷新一次；仍然失败时打开诊断，原始错误保留在下方供排查。")}</p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" variant="outline" disabled={state.loading || state.busy} onClick={() => void state.reload()}>{t("刷新客户端状态")}</Button>
          <a className="inline-flex h-8 items-center rounded-rex-sm border border-rex-border px-3 text-xs text-rex-text-muted hover:text-rex-text" href="/settings/diagnostics">{t("打开诊断")}</a>
        </div>
      </div>
      <details className="mt-3 text-xs">
        <summary className="cursor-pointer text-rex-text-muted">{t("查看原始读取错误")}</summary>
        <ul className="mt-2 space-y-1 text-rex-danger">{Object.entries(state.errors).map(([label, error]) => <li key={label} className="break-words">{label}{t("未读到：")}{error}</li>)}</ul>
      </details>
    </Panel>}
    {failure && <p role="alert" className="text-xs leading-6 text-rex-danger">{failure}</p>}
    {notice && <p role="status" className="text-xs leading-6 text-rex-cyan">{notice}</p>}
    {!state.loading && detectedIds.length === 0 && <Panel className="border-rex-orange/40 p-4 text-xs leading-6 text-rex-text-muted">
      <p className="font-medium text-rex-text-body">{facts.degraded.some((entry) => entry.item === 'clients') ? t("Agent 检测失败") : t("先安装一个 Agent 客户端")}</p>
      <p className="mt-1">{facts.degraded.some((entry) => entry.item === 'clients')
        ? t("写入入口已暂停。刷新客户端状态；如果仍失败，打开诊断查看环境和权限信息。")
        : t("AIOS 不会替你安装第三方 Agent。请先安装 Claude Code、Codex、Gemini CLI 等任一支持的客户端，回到这里刷新，再点击一键注入 AIOS。")}</p>
      <div className="mt-3 flex flex-wrap gap-2"><Button size="sm" variant="outline" disabled={state.loading || state.busy} onClick={() => void state.reload()}>{t("刷新客户端状态")}</Button><a className="inline-flex h-7 items-center rounded-rex-sm border border-rex-border px-2.5 text-xs text-rex-text-muted hover:text-rex-text" href="/settings/diagnostics">{t("打开诊断")}</a></div>
    </Panel>}
    {upgradable.length > 0 && <div className="flex flex-wrap items-center justify-between gap-3 rounded-rex-md border border-rex-orange/30 bg-rex-orange/5 px-4 py-2.5 text-xs text-rex-text-body"><span>{upgradable.length}  {t("个 Agent 有新版本：")}{upgradable.map(c => clientLabel(c.id).name).join('、')}</span><Button size="sm" variant="outline" onClick={() => upgradable.forEach(c => void previewUpdate(c))}>{t("全部更新")}</Button></div>}
    {ids.length === 0 && !state.loading && <Panel className="p-5 text-sm">{t("没有读到客户端条目，请检查上方读取结果。")}</Panel>}

    <Panel className="divide-y divide-rex-border overflow-hidden">
      {visibleIds.map(renderRow)}
      {rest.length > 0 && <div className="flex items-center justify-between px-4 py-2.5 sm:px-5">
        <button type="button" onClick={() => setShowRest(!showRest)} className="flex items-center gap-1.5 text-xs text-rex-text-muted hover:text-rex-text focus-visible:outline-2 focus-visible:outline-rex-cyan">
          
          {t("显示其余")} {rest.length}  {t("个")} <ChevronDown size={14} className={`transition-transform ${showRest ? 'rotate-180' : ''}`} />
        </button>
        <span className="text-[11px] text-rex-text-muted">{t("管理安装与显示")}</span>
      </div>}
    </Panel>

    <Panel className="flex flex-wrap items-center justify-between gap-3 p-4 text-xs">
      <span className="text-rex-text-muted">{t("AIOS 只管理已安装的 Agent")}</span>
      <span className="text-rex-text-muted">{t("第三方 Agent 需要先在官方渠道安装；安装完成后回到这里刷新。")}</span>
    </Panel>

    <AgentProfiles selected={selected} onApply={(targets) => { setSelected(prev => ({ ...prev, ...targets })); setNotice(t("已载入方案目标，点各客户端「应用默认目标」写入配置。")); }} />

    <Modal open={connection !== null} title={connection?.connected ? t("断开并还原客户端配置？") : t("写入客户端网关配置？")} description={connection?.connected ? t("只还原此客户端由 AIOS 持有且未被人工修改的配置，不停止网关服务。") : t("将使用当前网关端口 {value0}，默认目标 {value1}。实际写入前会重新检查状态；已有备份与漂移保护继续生效。", { value0: connection?.port || t("未知"), value1: connection?.target || 'auto' })} onOpenChange={open => { if (!open && !state.busy) setConnection(null); }}>
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={state.busy} onClick={() => setConnection(null)}>{t("取消")}</Button>
        <Button disabled={state.busy} onClick={() => {
          const pending = connection;
          if (!pending || !state.gateway) return;
          void run(async () => {
            if (!pending.connected && !pending.revision) throw new Error(t("请刷新模型目录后重新确认接入。"));
            await state.act('/api/model-routing/gateway', { action: pending.connected ? 'disconnect' : 'connect', client: pending.id, ...(pending.connected ? {} : { port: pending.port, target: pending.target, expectedRevision: pending.revision }), confirm: true });
            setSelected(prev => { const next = { ...prev }; delete next[pending.id]; return next; });
            setNotice(t("客户端配置操作已完成并重新读取；请以更新后的状态为准。"));
          }).finally(() => { setConnection(null); void state.reload(); });
        }}>{state.busy ? t("处理中…") : connection?.connected ? t("确认断开并还原") : t("确认写入接入配置")}</Button>
      </div>
    </Modal>
    {update && <ClientUpdateDialog preview={update} busy={state.busy} onClose={() => setUpdate(null)} onConfirm={() => void run(async () => {
      if (!updatePreviewSupported(update)) throw new Error(t("请重新获取有效更新预览。"));
      await state.act('/api/clients', { action: 'update', client: update.client.id, expectedRevision: update.revision, confirm: true });
      setNotice(t("更新命令已完成并重新读取版本；客户端不会自动重启。"));
      await state.reload();
    }).finally(() => setUpdate(null))} />}
  </div>;
}
