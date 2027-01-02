'use client';

import { t } from '../../../i18n/t.mjs';
import { useState } from 'react';
import { Badge, Button, Field, Input, Modal, Panel } from '../console-ui';
import { readLocalAgents, runLocalAgentAction } from './resource-client';
import type { LocalAgent, LocalAgentEntry, LocalAgentInventory, LocalAgentPreflightReport } from './resource-types';
import { useResourceInventory } from './use-resource-inventory';
import { RecoveryNotice } from '../recovery-notice';

const empty = (): LocalAgentEntry => ({ id: '', command: '', args: [], preflightArgs: ['--help'], env: {} });
const lines = (value: string) => value.split(/\r?\n/u).map(item => item.trim()).filter(Boolean);

export function LocalAgentPanel() {
  const { state, refresh } = useResourceInventory(readLocalAgents);
  const [editor, setEditor] = useState<LocalAgent | null | undefined>(undefined);
  return <Panel className="mb-4 p-4">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div><h2 className="text-sm font-semibold">{t("本地 Agent 加速配置")}</h2>
        <p className="mt-1 text-xs leading-5 text-rex-text-muted">{t("填写本地 CLI，先预检，通过后明确确认保存。只保存环境变量引用，不保存凭据。")}</p></div>
      <Button size="sm" onClick={() => setEditor(null)}>{t("添加 CLI Agent")}</Button>
    </div>
    {state.status === 'loading' && <p className="mt-3 text-xs text-rex-text-muted">{t("正在读取本地 Agent 配置…")}</p>}
    {state.status === 'error' && <div className="mt-3"><RecoveryNotice
      title={t("本地 Agent 配置暂时读不到")}
      message={t("请重试读取配置；已有本地 Agent 记录不会因这次失败改变。")}
      details={state.error}
      onRetry={refresh}
    /></div>}
    {state.status === 'ready' && <div className="mt-3 space-y-2">
      {state.data.agents.length === 0 && <p className="text-xs text-rex-text-muted">{t("尚未登记本地 CLI Agent。")}</p>}
      {state.data.agents.map(agent => <div key={agent.id} className="flex flex-wrap items-center gap-2 border-t border-rex-border pt-2 text-xs">
        <span className="font-medium">{agent.id}</span><span className="font-rex-mono text-rex-text-muted">{agent.command} {agent.args.join(' ')}</span>
        <Badge tone={agent.verified ? 'info' : 'warn'}>{agent.verified ? t("已确认") : t("未确认")}</Badge>
        <Button variant="outline" size="sm" onClick={() => setEditor(agent)}>{t("编辑 / 预检")}</Button>
      </div>)}
    </div>}
    {editor !== undefined && state.status === 'ready' && <LocalAgentEditor agent={editor} inventory={state.data} onClose={() => setEditor(undefined)} onChanged={() => { setEditor(undefined); refresh(); }} />}
  </Panel>;
}

function LocalAgentEditor({ agent, inventory, onClose, onChanged }: { agent: LocalAgent | null; inventory: LocalAgentInventory; onClose: () => void; onChanged: () => void }) {
  const [entry, setEntry] = useState<LocalAgentEntry>(agent ? { id: agent.id, command: agent.command, args: agent.args, preflightArgs: agent.preflightArgs, env: agent.env } : empty());
  const [preview, setPreview] = useState<LocalAgentPreflightReport | null>(null);
  const [confirmed, setConfirmed] = useState(false);
  const [running, setRunning] = useState(false);
  const [failure, setFailure] = useState('');
  const set = (patch: Partial<LocalAgentEntry>) => { setEntry(current => ({ ...current, ...patch })); setPreview(null); setConfirmed(false); setFailure(''); };
  const valid = /^[a-z0-9][a-z0-9._-]{0,63}$/iu.test(entry.id) && entry.command.trim().length > 0
    && entry.args.length <= 32 && entry.preflightArgs.length <= 8;
  async function preflight() {
    if (!valid || running) return;
    setRunning(true); setFailure(''); setPreview(null); setConfirmed(false);
    try { setPreview(await runLocalAgentAction('preflight', entry)); }
    catch (error) { setFailure(error instanceof Error ? error.message : String(error)); }
    finally { setRunning(false); }
  }
  async function save() {
    if (!preview?.ok || !confirmed || running) return;
    setRunning(true); setFailure('');
    try {
      const result = await runLocalAgentAction('save', entry, preview);
      if (!result.ok) throw new Error(result.error || t("保存被阻止。"));
      onChanged();
    } catch (error) { setFailure(error instanceof Error ? error.message : String(error)); }
    finally { setRunning(false); }
  }
  async function remove() {
    if (!agent || running || !window.confirm(t("确认移除这个本地 Agent 配置吗？"))) return;
    setRunning(true); setFailure('');
    try {
      const result = await runLocalAgentAction('remove', { id: agent.id }, { ok: true, status: 'passed', revision: inventory.revision });
      if (!result.ok) throw new Error(result.error || t("移除被阻止。"));
      onChanged();
    } catch (error) { setFailure(error instanceof Error ? error.message : String(error)); }
    finally { setRunning(false); }
  }
  return <Modal open onOpenChange={open => { if (!open && !running) onClose(); }} title={agent ? t("编辑本地 CLI Agent") : t("添加本地 CLI Agent")} description={t("预检会运行 CLI 的预检参数。只有预检通过并确认后才会保存为可执行配置。")} wide>
    <fieldset disabled={running} className="space-y-3">
      <Field label={t("标识") }><Input value={entry.id} onChange={event => set({ id: event.target.value })} /></Field>
      <Field label={t("命令") }><Input value={entry.command} onChange={event => set({ command: event.target.value })} placeholder="qwen" /></Field>
      <Field label={t("参数，每行一项") }><textarea className="min-h-20 w-full border border-rex-border bg-rex-bg p-2 font-rex-mono text-xs" value={entry.args.join('\n')} onChange={event => set({ args: lines(event.target.value) })} /></Field>
      <Field label={t("预检参数，每行一项") }><textarea className="min-h-14 w-full border border-rex-border bg-rex-bg p-2 font-rex-mono text-xs" value={entry.preflightArgs.join('\n')} onChange={event => set({ preflightArgs: lines(event.target.value) })} /></Field>
      <Field label={t("环境变量引用，每行 KEY=${NAME}") }><textarea className="min-h-14 w-full border border-rex-border bg-rex-bg p-2 font-rex-mono text-xs" value={Object.entries(entry.env).map(([key, value]) => `${key}=${value}`).join('\n')} onChange={event => set({ env: Object.fromEntries(lines(event.target.value).map(item => { const [key, ...rest] = item.split('='); return [key, rest.join('=')]; })) })} /></Field>
      <Button variant="outline" onClick={preflight} disabled={!valid || running}>{running ? t("正在预检…") : t("运行预检")}</Button>
    </fieldset>
    {failure && <p role="alert" className="mt-3 text-xs text-rex-danger">{failure}</p>}
    {preview && <div className="mt-4 space-y-2 border-t border-rex-border pt-3 text-xs">
      <p className={preview.ok ? 'text-rex-cyan' : 'text-rex-danger'}>{preview.ok ? t("预检通过") : t("预检阻止保存")}{preview.exitCode === null || preview.exitCode === undefined ? '' : ` · exit ${preview.exitCode}`}</p>
      {preview.stderr && <pre className="max-h-28 overflow-auto whitespace-pre-wrap text-rex-danger">{preview.stderr}</pre>}
      {preview.stdout && <pre className="max-h-28 overflow-auto whitespace-pre-wrap text-rex-text-muted">{preview.stdout}</pre>}
    </div>}
    {preview?.ok && <label className="mt-3 flex items-start gap-2 text-xs leading-5"><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />{t("我已核对预检结果，确认保存此 CLI 配置")}</label>}
    <div className="mt-4 flex flex-wrap gap-2"><Button onClick={save} disabled={!preview?.ok || !confirmed || running}>{t("确认保存")}</Button>{agent && <Button variant="outline" onClick={remove} disabled={running}>{t("移除配置")}</Button>}<Button variant="ghost" onClick={onClose} disabled={running}>{t("关闭")}</Button></div>
  </Modal>;
}
