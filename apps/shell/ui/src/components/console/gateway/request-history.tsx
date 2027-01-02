'use client';

import { t } from '../../../i18n/t.mjs';
import { useCallback, useEffect, useRef, useState } from 'react';
import { ArrowRight, FileClock, RefreshCw, Search } from 'lucide-react';
import { clientLabel } from '../../../lib/console-facts';
import {
  Badge,
  Button,
  Empty,
  Input,
  Loading,
  Modal,
  Panel,
  Select,
  SmallTitle,
} from '../console-ui';
import { RecoveryNotice } from '../recovery-notice';
import type { ModelOption } from '../model-routing/intent-routing-section';
import { ROLE_LABEL } from '../model-routing/labels';
import type { summarizeUsage } from '../../../lib/config/routing-decisions.mjs';

interface IntentFallback {
  stage: string;
  reason: string;
  originalIntentId?: string;
  originalModelId?: string;
  fallbackModelId: string;
}
interface Decision {
  recordKey: string;
  at?: string;
  clientId?: string;
  modelId?: string;
  role?: string;
  intent?: string;
  status?: number;
  error?: string;
  latencyMs?: number;
  providerId?: string;
  firstTokenMs?: number;
  costUsd?: number;
  classifierCostUsd?: number;
  baselineCostUsd?: number;
  baselineModelId?: string;
  usage?: { input_tokens?: number; prompt_tokens?: number; output_tokens?: number; cached_tokens?: number };
  intentFallback?: IntentFallback;
}
interface DecisionLog {
  period: string;
  provider: string;
  providers?: string[];
  usage?: ReturnType<typeof summarizeUsage>;
  counters: { requests: number; errors: number; autoRouted: number };
  recent: Decision[];
  byModel: Record<string, number>;
}

function timeLabel(at?: string) {
  const date = new Date(at || '');
  return Number.isNaN(date.getTime()) ? t("未记录时间") : date.toLocaleString('zh-CN', { hour12: false });
}
const isError = (entry: Decision) => Boolean(entry.error) || Number(entry.status) >= 400;

function dollars(value: number) {
  return value.toLocaleString('en-US', { style: 'currency', currency: 'USD', maximumFractionDigits: 9 });
}

function UsageSummary({ log }: { log: DecisionLog }) {
  const u = log.usage;
  const format = (n: number) => n.toLocaleString(undefined, { maximumFractionDigits: 1 });
  const ms = u?.firstTokenMs;
  const loss = (u?.savingsUsd ?? 0) < 0;
  const metrics = [
    { label: t("日志内请求"), value: format(log.counters.requests),
      detail: t("失败 {errors} · 重试成功 {recovered}", { errors: log.counters.errors, recovered: u?.recovered ?? '—' }) },
    { label: t("总 Token"), value: u?.tokens == null ? '—' : format(u.tokens),
      detail: u?.measured ? t("输入 {input} · 输出 {output}", { input: format(u.input), output: format(u.output) }) : t("上游未提供完整用量") },
    { label: t("估算费用"), value: u?.costUsd == null ? '—' : dollars(u.costUsd),
      detail: u?.priced ? t("已计价 {count} 条", { count: u.priced }) : t("需要单价和用量") },
    { label: loss ? t("比默认模型多花") : t("比默认模型节省"),
      value: u?.savingsUsd == null ? '—' : dollars(Math.abs(u.savingsUsd)),
      color: u?.savingsUsd ? (loss ? 'text-rex-orange' : 'text-rex-green') : '',
      detail: u?.compared ? t("对比 {count} 条", { count: u.compared }) +
        (u.savingsRate == null ? '' : ' · ' + Math.abs(u.savingsRate * 100).toFixed(1) + '%') : t("暂无可比的自动路由") },
  ];
  return (
    <>
      <dl className="grid grid-cols-2 gap-px border-y border-rex-border bg-rex-border lg:grid-cols-4">
        {metrics.map(item => (
          <div key={item.label} className="min-w-0 bg-rex-bg px-3 py-3 sm:px-5 sm:py-4">
            <dt className="text-xs font-medium text-rex-text-muted">{item.label}</dt>
            <dd className={`my-1 font-rex-display text-lg font-semibold tracking-tight tabular-nums [overflow-wrap:anywhere] sm:text-2xl ${item.color ?? ''}`}>{item.value}</dd>
            <dd className="text-xs text-rex-text-muted">{item.detail}</dd>
          </div>
        ))}
      </dl>
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2 bg-rex-panel/40 px-4 py-3 text-xs text-rex-text-muted sm:px-5">
        <span>{t("缓存命中率")} <strong className="ml-1 text-rex-text">{u?.cacheHitRate == null ? '—' : (100 * u.cacheHitRate).toFixed(2) + '%'}</strong></span>
        <span>{t("平均首字耗时")} <strong className="ml-1 text-rex-text">{ms == null ? '—' : ms < 1000 ? format(ms) + ' ms' : (ms / 1000).toFixed(2) + ' s'}</strong></span>
        {u?.tokensPerSecond != null && <span>{t("输出速度")} <strong className="ml-1 text-rex-text">{t("约 {rate} Token/秒", { rate: format(u.tokensPerSecond) })}</strong></span>}
        <details className="min-w-0 open:w-full sm:ml-auto">
          <summary className="cursor-pointer font-medium text-rex-cyan">{t("统计说明")}</summary>
          <div className="mt-2 space-y-1 leading-5">
            <p>{t("统计当前时间和供应商范围内保留的请求。搜索和结果筛选只影响下方明细。")}</p>
            <p>{t("按相同用量对比默认模型，含已知分类费用。仅统计单价和用量齐全的成功请求。")}</p>
            <p>{t("在自定义模型中填写单价")} · {t("费用为美元估算值，以供应商账单为准。")}</p>
            <p>{t("意图路由")} {log.counters.autoRouted}{u && <> · {t("用量记录 {measured} 条 · 首字计时 {timed} 条", u)}</>}</p>
            {!!u?.eligible && <p>{t("命中 {hits} / {total} 提示词 Token", { hits: format(u.cached), total: format(u.eligible) })}</p>}
          </div>
        </details>
      </div>
    </>
  );
}

export function RequestHistory({ active, models, onSetup }: {
  active: boolean;
  models: ModelOption[];
  onSetup: (section: 'overview' | 'providers') => void;
}) {
  const [log, setLog] = useState<DecisionLog | null>(null);
  const [error, setError] = useState('');
  const [refreshing, setRefreshing] = useState(false);
  const [query, setQuery] = useState('');
  const [result, setResult] = useState('all');
  const [period, setPeriod] = useState('all');
  const [provider, setProvider] = useState('');
  const [selected, setSelected] = useState<Decision | null>(null);
  // 每个请求用自己的 controller；abort 只影响它自己，不会锁住后续加载。
  // StrictMode 的 mount→cleanup→remount 会 abort 第一次请求，第二次必须能立即重发，
  // 不能依赖一个共享的 busy 锁（那会让 remount 的 load 被跳过，直到 5s 轮询才恢复）。
  const inFlight = useRef<Set<AbortController>>(new Set());
  const load = useCallback(async () => {
    const controller = new AbortController();
    inFlight.current.add(controller);
    setRefreshing(true);
    try {
      const params = new URLSearchParams({ limit: '100', period, provider });
      const response = await fetch(`/api/model-routing/decisions?${params}`, { signal: controller.signal });
      const body = await response.json();
      if (controller.signal.aborted) return;
      if (!response.ok) throw new Error(body.detail || body.error || t("读取失败"));
      setLog({ ...body, period, provider });
      setError('');
    } catch (cause) {
      if (!controller.signal.aborted) {
        setError(cause instanceof Error ? cause.message : String(cause));
      }
    } finally {
      inFlight.current.delete(controller);
      if (inFlight.current.size === 0) setRefreshing(false);
    }
  }, [period, provider]);

  useEffect(() => {
    if (!active) return;
    void load();
    const timer = window.setInterval(() => {
      if (!document.hidden && !inFlight.current.size) void load();
    }, 5000);
    return () => {
      for (const controller of inFlight.current) controller.abort();
      inFlight.current.clear();
      window.clearInterval(timer);
    };
  }, [active, load]);

  if (!log)
    return error ? (
      <RecoveryNotice
        title={t('recovery.requestHistory.title')}
        message={t('recovery.requestHistory.message')}
        details={error}
        onRetry={() => void load()}
      />
    ) : (
      <Loading label={t("正在读取请求记录…")} />
    );

  const matching = log.period === period && log.provider === provider;
  const labelOf = (id?: string) => models.find((model) => model.id === id)?.label || id || t("未记录模型");
  const rows = log.recent.filter((entry) => {
    const matchesResult = result === 'all' || (result === 'errors' ? isError(entry) : !isError(entry));
    const text = [entry.clientId, entry.modelId, labelOf(entry.modelId), entry.role, entry.intent]
      .join(' ')
      .toLowerCase();
    return matchesResult && text.includes(query.trim().toLowerCase());
  });

  const scoped = period !== 'all' || provider !== '';
  const narrowed = Boolean(query.trim()) || result !== 'all';
  const empty = matching && !scoped && log.counters.requests === 0;
  const resetFilters = () => {
    setQuery('');
    setResult('all');
    if (!log.recent.length) { setProvider(''); setPeriod('all'); }
  };

  return (
    <div className="space-y-5">
      {error && <RecoveryNotice
        title={t('recovery.requestHistory.title')}
        message={matching ? t('recovery.requestHistory.snapshotMessage') : t('recovery.requestHistory.message')}
        details={error}
        onRetry={() => void load()}
      />}
      <Panel className="overflow-hidden">
        <div className="flex flex-wrap items-center justify-between gap-3 px-4 py-4 sm:px-5">
          <h2 className="text-base font-semibold">{empty ? t("请求明细") : t("用量概览")}</h2>
          <div className="flex items-center gap-3 text-xs text-rex-text-muted sm:order-last">
            <span>{t("每 5 秒更新")}</span>
            <Button size="sm" variant="outline" disabled={refreshing} onClick={() => void load()}>
              <RefreshCw size={14} className={refreshing ? 'animate-spin motion-reduce:animate-none' : ''} />
              {t("刷新记录")}
            </Button>
          </div>
          {!empty && <div className="grid w-full grid-cols-2 gap-2 sm:ml-auto sm:flex sm:w-auto">
            <Select size="sm" aria-label={t("统计时间")} value={period} className="min-w-0 w-full sm:w-32"
              onValueChange={setPeriod} options={[
                { value: 'today', label: t("今天") }, { value: '7d', label: t("近 7 天") },
                { value: '30d', label: t("近 30 天") }, { value: 'all', label: t("全部时间") },
              ]} />
            <Select size="sm" aria-label={t("供应商")} value={provider} className="min-w-0 w-full sm:w-40"
              onValueChange={setProvider} options={[
                { value: '', label: t("全部供应商") },
                ...Array.from(new Set([...(log.providers ?? []), provider])).filter(Boolean).map(id => ({ value: id, label: id })),
              ]} />
          </div>}
        </div>
        {!matching && !error && <Loading label={t("正在读取请求记录…")} />}
        {matching && (log.counters.requests ? <UsageSummary log={log} /> : empty ? (
          <Empty icon={FileClock} title={t("还没有请求记录")}>
            <p>{t("客户端通过本机网关发出请求后，这里会显示用量、费用和实际使用的模型。")}</p>
            <div className="mt-5 flex flex-wrap justify-center gap-3">
              <Button size="sm" onClick={() => onSetup('overview')}>{t("查看网关与客户端")}</Button>
              <Button size="sm" variant="outline" onClick={() => onSetup('providers')}>{t("供应商与模型")}</Button>
            </div>
          </Empty>
        ) : (
          <Empty icon={FileClock} title={t("当前时间或供应商下没有记录。")}>
            <Button size="sm" variant="outline" onClick={resetFilters}>{t("清除筛选")}</Button>
          </Empty>
        ))}
      </Panel>
      {matching && log.recent.length > 0 && <Panel className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-3 border-b border-rex-border p-4 sm:px-5">
          <div className="mr-auto">
            <h2 className="text-base font-semibold">{t("请求明细")}</h2>
            <p className="mt-1 text-xs text-rex-text-muted" aria-live="polite">{narrowed
              ? t("最近 {total} 条中匹配 {count} 条", { total: log.recent.length, count: rows.length })
              : t("最近 {count} 条 · 按时间倒序", { count: log.recent.length })}</p>
          </div>
          <div className="flex w-full flex-wrap items-center gap-2 sm:w-auto">
            <div className="relative min-w-0 flex-1 basis-40 sm:w-64 sm:flex-none">
              <Search size={14} className="pointer-events-none absolute top-3 left-3 text-rex-text-muted" />
              <Input aria-label={t("搜索请求")} className="pl-9"
                placeholder={t("搜索客户端、模型或意图…")} value={query} onChange={event => setQuery(event.target.value)} />
            </div>
            <Select aria-label={t("筛选请求结果")} value={result} onValueChange={setResult} className="w-32"
              options={[
                { value: 'all', label: t("全部结果") }, { value: 'success', label: t("未记录错误") },
                { value: 'errors', label: t("仅失败") },
              ]} />
            {narrowed && <Button size="sm" variant="ghost" onClick={resetFilters}>{t("清除筛选")}</Button>}
          </div>
        </div>
        {rows.length === 0 ? (
          <Empty icon={FileClock} title={t("没有符合条件的请求")}>{t("换个关键词或选择全部结果。")}</Empty>
        ) : (
          <table className="w-full text-left text-xs max-lg:block">
            <thead className="bg-rex-panel/60 text-rex-text-muted max-lg:sr-only">
              <tr>
                {[t("时间 / 客户端"), t("实际模型"), t("路由依据"), t("结果"), t("耗时"), t("估算费用"), t("详情")].map(title => (
                  <th key={title} className="px-4 py-3 font-medium">{title}</th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-rex-border max-lg:block">
              {rows.map((entry, index) => {
                const failed = isError(entry);
                const success = !failed && entry.status != null && entry.status >= 200 && entry.status < 300;
                const label = labelOf(entry.modelId);
                return (
                  <tr key={entry.recordKey} className="hover:bg-rex-panel/40 max-lg:grid max-lg:grid-cols-[minmax(0,1fr)_auto] max-lg:items-center max-lg:gap-2 max-lg:p-4 lg:[&>td]:px-4 lg:[&>td]:py-3">
                    <td>
                      <span className="block break-words font-medium">{entry.clientId ? clientLabel(entry.clientId).name : t("未标记客户端")}</span>
                      <span className="mt-1 block text-rex-text-muted">{timeLabel(entry.at)}</span>
                    </td>
                    <td className="max-w-64 break-all max-lg:col-span-2">
                      <span className="block font-medium">{label}</span>
                      {label !== entry.modelId && <span className="mt-1 block font-rex-mono text-[11px] text-rex-text-muted">{entry.modelId}</span>}
                    </td>
                    <td className="break-words text-rex-text-muted max-lg:col-span-2">
                      {entry.intent ? t("意图 · {value0}", { value0: entry.intent }) : entry.role ? ROLE_LABEL[entry.role] || entry.role : t("默认路由")}
                      {entry.intentFallback && <Badge tone="warn" className="ml-2" title={entry.intentFallback.reason}>{t("已切换模型")}</Badge>}
                    </td>
                    <td className="max-lg:col-start-2 max-lg:row-start-1 max-lg:text-right">
                      <Badge tone={failed ? 'danger' : success ? 'ok' : 'neutral'}>
                        {failed ? t("失败") : success ? t("成功") : t("未记录状态")}{entry.status ? ' · ' + entry.status : ''}
                      </Badge>
                    </td>
                    <td className="tabular-nums text-rex-text-muted">
                      <span className="lg:hidden">{t("耗时")} </span>{entry.latencyMs != null ? entry.latencyMs + ' ms' : '—'}
                    </td>
                    <td className="tabular-nums max-lg:text-right">{entry.costUsd == null ? '—' : dollars(entry.costUsd)}</td>
                    <td className="max-lg:col-span-2">
                      <Button size="sm" variant="ghost" className="text-rex-cyan max-lg:w-full max-lg:bg-rex-panel"
                        aria-label={t("查看请求 {value0}", { value0: index + 1 })} onClick={() => setSelected(entry)}>
                        {t("详情")} <ArrowRight size={14} />
                      </Button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        )}
      </Panel>}
      {matching && Object.keys(log.byModel).length > 1 && (
        <Panel className="p-5">
          <SmallTitle>{t("模型请求分布")}</SmallTitle>
          <div className="grid gap-4 md:grid-cols-2">
            {Object.entries(log.byModel)
              .sort((a, b) => b[1] - a[1])
              .slice(0, 8)
              .map(([model, count]) => (
                <div key={model}>
                  <div className="mb-2 flex items-center justify-between gap-3 text-xs">
                    <span className="truncate">{labelOf(model)}</span>
                    <span className="shrink-0 font-rex-mono text-rex-text-muted">{count}  {t("次")}</span>
                  </div>
                  <div className="h-1 rounded-full bg-rex-panel-strong">
                    <div
                      className="h-full rounded-full bg-rex-cyan/70"
                      style={{ width: `${Math.max(1, (count / Math.max(1, log.counters.requests)) * 100)}%` }}
                    />
                  </div>
                </div>
              ))}
          </div>
        </Panel>
      )}
      <Modal
        open={selected !== null}
        onOpenChange={(open) => {
          if (!open) setSelected(null);
        }}
        title={t("请求详情")}
        description={t("仅展示决策元数据，不展示请求正文、密钥或响应内容。")}
      >
        {selected && (
          <dl className="grid grid-cols-[90px_minmax(0,1fr)] gap-x-3 gap-y-4 text-xs">
            <dt className="text-rex-text-muted">{t("记录时间")}</dt>
            <dd>{timeLabel(selected.at)}</dd>
            <dt className="text-rex-text-muted">{t("实际模型")}</dt>
            <dd className="break-all">{selected.modelId || t("未记录")}</dd>
            <dt className="text-rex-text-muted">{t("路由依据")}</dt>
            <dd>{selected.intent || selected.role || t("默认路由")}</dd>
            {selected.intentFallback && (
              <>
                <dt className="text-rex-text-muted">{t("回落原因")}</dt>
                <dd className="break-all text-rex-danger">
                  {selected.intentFallback.stage} · {selected.intentFallback.reason}
                  <span className="block">{t("实际执行: {value0}", { value0: selected.intentFallback.fallbackModelId })}</span>
                  {selected.intentFallback.originalIntentId
                    ? t("（原意图 {value0} → {value1}）", { value0: selected.intentFallback.originalIntentId, value1: selected.intentFallback.originalModelId })
                    : ''}
                </dd>
              </>
            )}
            <dt className="text-rex-text-muted">{t("耗时")}</dt>
            <dd>{selected.latencyMs != null ? selected.latencyMs + ' ms' : '—'}</dd>
            <dt className="text-rex-text-muted">{t("输入 tokens")}</dt>
            <dd>{selected.usage?.prompt_tokens ?? selected.usage?.input_tokens ?? t("未记录")}</dd>
            {selected.costUsd != null && <>
              <dt className="text-rex-text-muted">{t("估算费用")}</dt>
              <dd>{dollars(selected.costUsd)}</dd>
            </>}
            {selected.classifierCostUsd != null && <>
              <dt className="text-rex-text-muted">{t("其中分类费")}</dt>
              <dd>{dollars(selected.classifierCostUsd)}</dd>
            </>}
            {selected.baselineCostUsd != null && <>
              <dt className="text-rex-text-muted">{t("默认模型估算")}</dt>
              <dd className="break-all">{dollars(selected.baselineCostUsd)} · {selected.baselineModelId}</dd>
            </>}
            <dt className="text-rex-text-muted">{t("输出 tokens")}</dt>
            <dd>{selected.usage?.output_tokens ?? t("未记录")}</dd>
            {selected.usage?.cached_tokens != null && <>
              <dt className="text-rex-text-muted">{t("缓存读取")}</dt>
              <dd>{selected.usage.cached_tokens}</dd>
            </>}
            {selected.firstTokenMs != null && <>
              <dt className="text-rex-text-muted">{t("首字耗时")}</dt>
              <dd>{selected.firstTokenMs} ms</dd>
            </>}
            {selected.providerId && <>
              <dt className="text-rex-text-muted">{t("供应商")}</dt>
              <dd className="break-all">{selected.providerId}</dd>
            </>}
            <dt className="text-rex-text-muted">{t("错误")}</dt>
            <dd className="break-all">{selected.error || t("未记录错误")}</dd>
          </dl>
        )}
      </Modal>
    </div>
  );
}
