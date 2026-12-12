'use client';

import { useEffect, useState } from 'react';
import { ArrowUpRight, Undo2 } from 'lucide-react';
import { t } from '../../../../i18n/t.mjs';
import { clientLabel } from '../../../../lib/console-facts';
import { Badge, Button, InlineFeedback } from '../../console-ui';
import type { RoutingController } from '../use-routing-config';
import type { GatewayStatus } from '../gateway-control';
import type { LatestRequest } from '../agent-overview';
import { DefaultPicker } from './default-picker';

function requestTime(at?: string) {
  if (!at || !Number.isFinite(Date.parse(at))) return '';
  return new Date(at).toLocaleString(undefined, { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', second: '2-digit' });
}

function LastRequest({ latest, routing, onHistory }: {
  latest?: LatestRequest; routing: RoutingController; onHistory: () => void;
}) {
  const entry = latest?.entry;
  const known = routing.chatDefault.savedModels.find(item => item.id === entry?.modelId);
  const failed = !!entry?.error || Number(entry?.status) >= 400;
  const name = !latest ? t("正在读取…") : latest.unavailable ? t("请求记录暂不可用")
    : !entry ? t("暂无请求") : known?.label || entry.modelId || t("未记录模型");
  const result = entry?.status ? `HTTP ${entry.status}` : '';
  const detail = [entry?.clientId && clientLabel(entry.clientId).name, entry?.providerId,
    failed ? [t("请求失败"), result].filter(Boolean).join(' ') : result, requestTime(entry?.at)].filter(Boolean).join(' · ');

  return <div className="min-w-0 border-t border-rex-border pt-4 @2xl:border-l @2xl:border-t-0 @2xl:pl-5 @2xl:pt-0">
    <div className="flex flex-wrap items-center justify-between gap-1">
      <h3 className="text-xs font-medium text-rex-text-muted">{t("最近一次请求")}</h3>
      <Button size="sm" variant="ghost" onClick={onHistory}>{t("查看请求记录")}<ArrowUpRight size={14} /></Button>
    </div>
    <p className="mt-1 break-all text-base font-semibold">{name}</p>
    {detail && <p className={`mt-1 break-words text-xs leading-5 ${failed ? 'text-rex-danger' : 'text-rex-text-muted'}`}>{detail}</p>}
  </div>;
}

export function ChatOverview({ routing, status, latest, error, checking, busy, onModels, onHistory }: {
  routing: RoutingController; status: GatewayStatus | null; latest?: LatestRequest;
  error: boolean; checking: boolean; busy: boolean; onModels: () => void; onHistory: () => void;
}) {
  const { chatDefault: chat, targets, hash, editable } = routing;
  const locked = busy || routing.status !== 'ready';
  const mismatch = !checking && !error && !!status?.configuredRevision && !!hash && status.configuredRevision !== hash;
  const hasTargets = targets.length > 0;
  const noSource = !editable?.providers.length;
  const loaded = !checking && !error && !status?.stale && status?.running && status.ready && status.defaultRouteReady !== false &&
    status.loadedRevision === hash && !!hash && !status.needsReload && !mismatch;
  const state = mismatch ? t("配置已在别处修改") : chat.changed ? t("待保存")
    : error || !status || status.stale ? t("运行状态未知")
    : checking ? t("正在读取…")
    : !status.running ? t("网关未启动")
    : status.needsReload ? t("待重新加载")
    : !status.ready || status.defaultRouteReady === false ? t("默认路由未就绪")
    : routing.dirty ? t("待保存") : loaded ? t("已加载") : t("未确认加载");
  const previous = targets.find(item => item.id === chat.persisted);
  const previousName = chat.persisted === 'auto' ? t("自动选择") : previous?.label || chat.persisted;
  // Only remember a default when the listener has confirmed this exact snapshot.
  const [confirmed, setConfirmed] = useState<{ revision: string; label: string }>();
  const confirmedName = loaded && !routing.dirty && chat.label;
  useEffect(() => {
    if (confirmedName) setConfirmed({ revision: hash, label: confirmedName });
  }, [confirmedName, hash]);
  const runningDefault = !error && status?.running && status.ready && !status.stale && confirmed &&
    confirmed.revision === status.loadedRevision && (chat.changed || status.needsReload) ? confirmed.label : '';
  const title = !editable ? routing.error ? t("配置读取失败") : t("正在读取…")
    : !hasTargets ? t("还没有可选模型") : chat.label || (chat.active ? t("所选模型不可用") : t("未指定默认模型"));
  const hint = mismatch ? t("请重新读取配置，再切换模型。")
    : runningDefault ? t("当前加载的默认模型：{name}", { name: runningDefault })
    : chat.changed && previousName ? t("保存前的默认模型：{name}", { name: previousName })
    : !hasTargets && noSource ? t("可从本机 Magpie 读取列表，或添加其他供应商。")
    : !hasTargets ? t("请添加模型，或启用已有模型。")
    : !chat.active && targets.length === 1 ? t("仅有一个候选：{name}", { name: targets[0].label })
    : t("客户端指定的模型和角色规则优先。");

  return <section aria-label={t("普通对话模型")} className="@container">
    <div className="grid min-h-[264px] min-w-0 content-start gap-5 @2xl:min-h-[88px] @2xl:grid-cols-[minmax(0,1.15fr)_minmax(0,1fr)]">
      <div className="min-w-0">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <h2 className="text-xs font-medium text-rex-text-muted">{t("普通对话默认")}</h2>
            {editable && hasTargets && <Badge tone={chat.changed || mismatch || status?.needsReload ? 'warn' : loaded && !routing.dirty ? 'ok' : 'neutral'}>{state}</Badge>}
          </div>
          {routing.error || mismatch ? !routing.dirty && <Button size="sm" variant="outline" disabled={locked && !routing.error} onClick={() => void routing.reload()}>{t("重新读取配置")}</Button>
            : editable && <DefaultPicker routing={routing} disabled={locked} onModels={onModels} />}
        </div>
        <div className="mt-1 flex flex-wrap items-baseline gap-x-2">
          <p className="min-w-0 break-all text-lg font-semibold">{title}</p>
          {chat.provider && <span className="break-all text-xs text-rex-text-muted">{chat.provider}</span>}
        </div>
        {editable && <div className="mt-1 flex flex-wrap items-center gap-x-2 text-xs leading-5 text-rex-text-muted">
          <p className="min-w-0 [overflow-wrap:anywhere]">{hint}</p>
          {chat.changed && !chat.onlyChange && <Button size="sm" variant="ghost" disabled={locked} onClick={chat.undo}><Undo2 size={13} />{t("撤销切换")}</Button>}
        </div>}
        {chat.onlyChange && <div className="mt-3 space-y-2 border-t border-rex-border pt-3">
          <p className="text-xs leading-5 text-rex-text-muted" role="status">
            {status?.running ? t("保存后需重启网关，新模型才会生效。") : t("保存后，下次启动网关时生效。")}
          </p>
          <div className="flex flex-wrap gap-2">
            <Button size="sm" disabled={locked || mismatch || !!routing.error} onClick={() => void routing.save()}>
              {routing.status === 'saving' ? t("保存中…") : t("保存切换")}
            </Button>
            <Button size="sm" variant="ghost" disabled={locked} onClick={chat.undo}><Undo2 size={13} />{t("撤销切换")}</Button>
          </div>
          {routing.feedback?.tone === 'error' && <InlineFeedback feedback={routing.feedback} />}
        </div>}
      </div>
      <LastRequest latest={latest} routing={routing} onHistory={onHistory} />
    </div>
  </section>;
}
