'use client';

import { t } from '../../i18n/t.mjs';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useT } from '../../i18n/provider';
import {
  AlertTriangle,
  ArrowLeft,
  BookOpen,
  CircleDashed,
  FileText,
  FolderSearch,
  Gauge,
  Search,
  ShieldCheck,
} from 'lucide-react';

import { MEMO_SCOPE_LABELS, type ConsoleFacts, type FactMemory } from '../../lib/console-facts';
import type { NavId } from '../../lib/console-navigation';
import { Badge, Button, Empty, Field, Input, Modal, Panel, Textarea } from './console-ui';
import { MemoryDetail } from './flows/memory-detail';
import { MemoryOnboarding } from './flows/memory-onboarding';
import { ProjectButton } from './flows/project-button';
import { RecoveryNotice } from './recovery-notice';
import { SectionDetails, SectionHeader, SubNav } from '../ui/section-shell';

/** 列表上的筛选片：每一个都对应 events.jsonl 里真实存在的字段值，不是造出来的分类。 */
const FACETS: Array<[string, string, (memory: FactMemory) => boolean]> = [
  ['all', t("全部"), () => true],
  ['checkpoint', t("里程碑"), (memory) => memory.checkpoint],
  ['verified', t("已验证"), (memory) => memory.claimStatus === 'verified'],
  ['unclaimed', t("未标注"), (memory) => memory.claimStatus === null],
];

export function MemoryWorkspace({
  facts,
  target,
  sub = 'list',
  navigate,
}: {
  facts: ConsoleFacts;
  target: { id: string; nonce: number };
  sub?: string;
  navigate: (view: NavId, sub?: string) => void;
}) {
  const t = useT();
  const tabs = [
    { id: 'list', label: t('列表'), href: '/memory' },
    { id: 'storage', label: t('存储与预算'), href: '/memory/storage' },
  ];
  return (
    <>
      <SectionHeader
        eyebrow={t('console.eyebrow.memory')}
        title={t('经验留下来，下一次接着用。')}
        description={sub === 'storage' ? t('memory.storageDescription') : t('本机 {value0} 条记忆记录。', { value0: facts.memoryTotals?.events ?? facts.memories.length })}
        action={sub === 'list' ? <Button variant="outline" onClick={() => window.location.reload()}><Gauge size={15} />{t('重新采集')}</Button> : undefined}
      />
      <SubNav ariaLabel={t('记忆导航')} items={tabs} current={sub === 'storage' ? 'storage' : 'list'} onNavigate={(next) => navigate('memory', next)} />
      <MemoryOnboarding facts={facts} onOpenAgent={() => navigate('home')} onRetry={() => window.location.reload()} />
      {sub === 'storage' ? <MemoryStorage facts={facts} /> : <MemoryList facts={facts} target={target} />}
    </>
  );
}

function MemoryList({
  facts,
  target,
}: {
  facts: ConsoleFacts;
  target: { id: string; nonce: number };
}) {
  const [space, setSpace] = useState('all');
  const [facet, setFacet] = useState('all');
  const [query, setQuery] = useState('');
  const [selectedId, setSelectedId] = useState(facts.memories[0]?.id ?? '');
  const [usefulDone, setUsefulDone] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  const [actionError, setActionError] = useState<string | null>(null);
  const [actionErrorDetails, setActionErrorDetails] = useState<string | null>(null);
  const [updateOpen, setUpdateOpen] = useState(false);
  const [replacement, setReplacement] = useState('');
  const [serverSearch, setServerSearch] = useState<{ query: string; entries: Array<{ id: string; at: string; text: string }>; truncated: boolean; error: string | null } | null>(null);
  const [searching, setSearching] = useState(false);
  const requestRef = useRef(0);

  useEffect(() => {
    if (!target.id) return;
    setSelectedId(target.id);
    setQuery('');
    setFacet('all');
    setSpace('all');
  }, [target.id, target.nonce]);

  const loaded = space === 'all' ? facts.memories : facts.memories.filter((memory) => memory.space === space);
  const facetMatch = FACETS.find(([id]) => id === facet)?.[2] ?? (() => true);
  const rows = useMemo(
    () =>
      loaded
        .filter((memory) => facetMatch(memory))
        .filter((memory) => !query.trim() || memory.text.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()))
        .sort((left, right) => right.ts.localeCompare(left.ts)),
    [loaded, facet, query, facetMatch],
  );
  const selected = rows.find((memory) => memory.id === selectedId) ?? rows[0];

  function chooseSpace(next: string) {
    setSpace(next);
    setSelectedId('');
    setServerSearch(null);
  }

  /** 全文搜索走服务端真实 `memo search`：排序、退出召回、supersede 规则归 AIOS，不在浏览器里重算一份。 */
  async function runServerSearch() {
    const term = query.trim();
    if (!term) {
      setServerSearch(null);
      return;
    }
    const token = ++requestRef.current;
    setSearching(true);
    setActionError(null);
    setActionErrorDetails(null);
    try {
      const response = await fetch(`/api/memory?q=${encodeURIComponent(term)}&limit=20`, { cache: 'no-store' });
      const payload = (await response.json()) as {
        entries?: Array<{ id: string; at: string; text: string }>;
        truncated?: boolean;
        error?: string | null;
      };
      if (token !== requestRef.current) return;
      setServerSearch({
        query: term,
        entries: payload.entries ?? [],
        truncated: payload.truncated === true,
        error: payload.error ?? (response.ok ? null : `HTTP ${response.status}`),
      });
    } catch (error) {
      if (token !== requestRef.current) return;
      setServerSearch({
        query: term,
        entries: [],
        truncated: false,
        error: error instanceof Error ? error.message : String(error),
      });
    } finally {
      if (token === requestRef.current) setSearching(false);
    }
  }

  /** 两个动作都打到真实白名单（`/api/memory` POST），命令原文与结果如实回报。 */
  async function runAction(action: 'memo.useful' | 'memo.supersede', text?: string) {
    if (!selected) return;
    setBusy(true);
    setActionError(null);
    setActionErrorDetails(null);
    try {
      const response = await fetch('/api/memory', {
        method: 'POST',
        headers: { 'content-type': 'application/json' },
        body: JSON.stringify({ action, id: selected.id, text: text ?? '', confirm: true }),
      });
      const payload = (await response.json()) as { ok?: boolean; output?: string; error?: string | null };
      if (!response.ok || payload.ok !== true) {
        setActionError(t('recovery.memoryAction.message'));
        setActionErrorDetails(payload.error || `HTTP ${response.status}`);
        return false;
      }
      if (action === 'memo.useful') setUsefulDone((previous) => [...previous, selected.id]);
      return true;
    } catch (error) {
      setActionError(t('recovery.memoryAction.message'));
      setActionErrorDetails(error instanceof Error ? error.message : String(error));
      return false;
    } finally {
      setBusy(false);
    }
  }

  async function submitSupersede() {
    const trimmed = replacement.trim();
    if (!selected || trimmed.length < 8) return;
    const ok = await runAction('memo.supersede', trimmed);
    if (ok) {
      setUpdateOpen(false);
      setReplacement('');
      // 旧条目退出召回是 CLI 的结果，不是页面自己改的状态：这里只说明接下来会看到什么。
      setActionError(null);
      setActionErrorDetails(null);
    }
  }

  return (
    <>
      <div className="grid overflow-hidden rounded-none border-2 border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-paper,var(--color-rex-bg))] shadow-[var(--rw-card-shadow,none)] lg:h-[min(740px,calc(100dvh-230px))] lg:min-h-[580px] lg:grid-cols-[minmax(0,1fr)_minmax(340px,1.1fr)]">
        <section aria-label={t("记忆列表")} className="flex min-h-0 min-w-0 flex-col border-b-2 border-[var(--rw-strong,var(--color-rex-border))] lg:border-r-2 lg:border-b-0">
          <div className="shrink-0 border-b border-[var(--rw-grid,var(--color-rex-border))] p-4">
            <div className="mb-3 flex items-center justify-between gap-2">
              <h2 className="truncate text-sm font-semibold">
                {space === 'all' ? t("全部记忆") : `space · ${space}`}
              </h2>
              <span className="shrink-0 text-xs text-rex-text-muted">{rows.length}  {t("条")}</span>
            </div>
            <div className="relative">
              <Search size={15} className="pointer-events-none absolute top-1/2 left-3 -translate-y-1/2 text-rex-text-muted" />
              <Input
                aria-label={t("搜索记忆内容")}
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter') void runServerSearch();
                }}
                placeholder={t("搜索已加载记录；回车跑一次真实 memo search…")}
                className="pl-9"
              />
            </div>
            <div className="mt-3 flex flex-wrap gap-1">
              {FACETS.map(([id, label]) => (
                <button
                  key={id}
                  onClick={() => setFacet(id)}
                  aria-pressed={facet === id}
                  className={`rounded-none border px-2.5 py-1 text-[11px] focus-visible:outline-2 focus-visible:outline-rex-cyan ${facet === id ? 'border-[var(--rw-strong,var(--color-rex-border))] bg-[var(--rw-selection,var(--color-rex-panel-strong))] font-bold text-[var(--rw-selection-ink,var(--color-rex-text))]' : 'border-transparent text-rex-text-muted hover:border-[var(--rw-grid,var(--color-rex-border))] hover:bg-[var(--rw-recessed,var(--color-rex-panel))] hover:text-rex-text'}`}
                >
                  {label}
                </button>
              ))}
            </div>
          </div>
          {searching ? (
            <div role="status">
              <Empty icon={CircleDashed} title={t("正在跑 memo search…")}>
                {t("正在查询本机记忆，稍后会显示结果。")}
              </Empty>
            </div>
          ) : serverSearch ? (
            <div className="max-h-[420px] overflow-y-auto lg:min-h-0 lg:max-h-none lg:flex-1">
              <p className="border-b border-[var(--rw-grid,var(--color-rex-border))] px-5 py-3 text-[11px] text-rex-text-muted">
                `memo search “{serverSearch.query}{t("”` 命中")} {serverSearch.entries.length}  {t("条")}
                {serverSearch.truncated ? t("（已到上限，可能还有）") : ''}
              </p>
              {serverSearch.error && <div className="p-4"><RecoveryNotice
                title={t('recovery.memorySearch.title')}
                message={t('recovery.memorySearch.message')}
                details={serverSearch.error}
                onRetry={() => void runServerSearch()}
              /></div>}
              {serverSearch.entries.map((entry) => (
                <button
                  key={entry.id}
                  onClick={() => setSelectedId(entry.id)}
                  className={`relative w-full border-b border-[var(--rw-grid,var(--color-rex-border))] px-5 py-4 text-left last:border-0 focus-visible:outline-2 focus-visible:outline-rex-cyan ${entry.id === selectedId ? 'bg-[var(--rw-selection,var(--color-rex-panel-strong))] before:absolute before:inset-y-0 before:left-0 before:w-1 before:bg-[var(--rw-strong,var(--color-rex-border))]' : 'hover:bg-[var(--rw-recessed,var(--color-rex-panel))]'}`}
                >
                  <p className="mb-1 text-[10px] text-rex-text-muted">{entry.at}</p>
                  <p className="line-clamp-3 text-xs leading-5 text-rex-text-body">{entry.text}</p>
                  <p className="mt-2 break-all font-rex-mono text-[10px] text-rex-text-muted">{entry.id}</p>
                </button>
              ))}
              {serverSearch.entries.length === 0 && !serverSearch.error && (
                <Empty icon={FolderSearch} title={t("真实搜索没有命中")}>
                  <p>{t("这个词在这台机器的记忆里没匹配上。搜索不是错误，没命中就是没命中。")}</p>
                </Empty>
              )}
            </div>
          ) : rows.length === 0 ? (
            <Empty icon={BookOpen} title={query ? t("没有匹配的记忆") : t("这里还没有记忆")}>
              <p>
                {query
                  ? t("换一个词，或按回车让本机 CLI 再搜一次。")
                  : facts.memories.length === 0
                    ? t("这台机器上还没有 memo 记录。产生第一条之后，它会按最近记录出现在这里。")
                    : t("当前筛选条件下没有记录；换一个片或清除筛选。")}
              </p>
              {query && (
                <Button
                  variant="outline"
                  className="mt-4"
                  onClick={() => {
                    setQuery('');
                    setFacet('all');
                  }}
                >
                  
                  {t("清除筛选")}
                </Button>
              )}
            </Empty>
          ) : (
            <ul className="max-h-[420px] overflow-y-auto lg:min-h-0 lg:max-h-none lg:flex-1">
              {rows.map((memory) => (
                <li key={memory.id}>
                  <button
                    onClick={() => setSelectedId(memory.id)}
                    aria-pressed={selected?.id === memory.id}
                    className={`relative w-full border-b border-[var(--rw-grid,var(--color-rex-border))] px-5 py-4 text-left transition-colors duration-150 last:border-0 motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-rex-cyan ${selected?.id === memory.id ? 'bg-[var(--rw-selection,var(--color-rex-panel-strong))] before:absolute before:inset-y-0 before:left-0 before:w-1 before:bg-[var(--rw-strong,var(--color-rex-border))]' : 'hover:bg-[var(--rw-recessed,var(--color-rex-panel))]'}`}
                  >
                    <div className="mb-2 flex items-center gap-2 text-[10px] text-rex-text-muted">
                      <span>{memory.space}</span>
                      <span>·</span>
                      <span>{memory.ts.slice(5, 10)}</span>
                      {memory.checkpoint && <Badge tone="info">{t("里程碑")}</Badge>}
                      {memory.scope && memory.scope !== 'project_shared' && (
                        <Badge tone="neutral">{MEMO_SCOPE_LABELS[memory.scope] ?? memory.scope}</Badge>
                      )}
                    </div>
                    <h3 className="text-sm leading-6 font-semibold line-clamp-1">{memory.excerpt}</h3>
                    <p className="mt-1.5 line-clamp-2 text-xs leading-5 text-rex-text-muted">{memory.text}</p>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </section>
        <section aria-label={t("记忆详情")} className="min-h-0 min-w-0 overflow-y-auto p-6">
          {!selected ? (
            <Empty icon={FileText} title={t("让记忆有来有回")}>
              
              {t("选择一条记录，查看完整事实、来源和它后来的变化。")}
            </Empty>
          ) : (
            <MemoryDetail
              memory={selected}
              useful={usefulDone.includes(selected.id)}
              busy={busy}
              actionError={actionError}
              actionErrorDetails={actionErrorDetails}
              onUseful={() => void runAction('memo.useful')}
              onUpdate={() => {
                setReplacement('');
                setUpdateOpen(true);
              }}
              onFollow={(id) => {
                setSelectedId(id);
                setFacet('all');
                setQuery('');
                setServerSearch(null);
              }}
            />
          )}
        </section>
      </div>
      <Modal
        open={updateOpen}
        onOpenChange={setUpdateOpen}
        title={t("更新这条事实")}
        description={t("新增一条并取代它：旧记录保留但退出召回，历史可追溯。这一步会真的写入本机记忆文件。")}
      >
        <div className="mb-4 rounded-none border border-[var(--rw-grid,var(--color-rex-border))] bg-[var(--rw-recessed,var(--color-rex-panel))] p-3 text-sm leading-6 text-rex-text-muted">
          
          {t("原记录：")}{selected?.excerpt.slice(0, 80)}
        </div>
        <Field label={t("现在应该记住什么")} hint={t("8–2000 字符；命令是 aios memo add <文本> --supersedes <id>")}>
          <Textarea
            rows={4}
            value={replacement}
            onChange={(event) => setReplacement(event.target.value)}
          />
        </Field>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" onClick={() => setUpdateOpen(false)}>
            <ArrowLeft size={14} />
            
            {t("取消")}
          </Button>
          <Button disabled={replacement.trim().length < 8 || busy} onClick={() => void submitSupersede()}>
            {busy ? t("执行中") : t("写入并取代")}
          </Button>
        </div>
      </Modal>
    </>
  );
}

function MemoryStorage({ facts }: { facts: ConsoleFacts }) {
  const t = useT();
  const pinnedBudget = facts.memoryPinnedBudget?.[0] ?? null;
  return (
    <div className="space-y-5">
      <Panel className="p-5">
        <h2 className="text-sm font-semibold">{t('memory.storageSpaces')}</h2>
        <div className="mt-4 grid gap-3 sm:grid-cols-2 lg:grid-cols-3">
          {facts.memorySpaces.map((entry) => (
            <div key={entry.spaceKey} className="rounded-none border border-[var(--rw-grid,var(--color-rex-border))] bg-[var(--rw-recessed,var(--color-rex-panel))] p-4">
              <p className="font-medium">{entry.space}</p>
              <p className="mt-2 text-xs text-rex-text-muted">{entry.events} {t('条')} · {Math.round(Number(entry.chars ?? 0) / 1024)} KB</p>
            </div>
          ))}
          {facts.memorySpaces.length === 0 && <p className="text-xs text-rex-text-muted">{t('memory.noSpaces')}</p>}
        </div>
      </Panel>
      <Panel className="p-5">
        <h2 className="text-sm font-semibold">{t('常驻记忆预算')}</h2>
        {pinnedBudget ? <p className="mt-2 text-sm text-rex-text-muted">{pinnedBudget.chars} / {pinnedBudget.maxChars} {t('字符')}{pinnedBudget.truncated ? ` · ${t('memory.budgetTruncated')}` : ''}</p> : <p className="mt-2 text-xs text-rex-text-muted">{t('memory.budgetUnavailable')}</p>}
      </Panel>
      <SectionDetails>
        <div className="space-y-3">
          <p><ShieldCheck size={14} className="mr-1 inline text-rex-cyan" />{t('memory.storageExplanation')}</p>
          <p>{t('出处：')}{facts.sources.find((source) => source.field === 'memories')?.origin ?? t('未记录')}</p>
        </div>
      </SectionDetails>
    </div>
  );
}
