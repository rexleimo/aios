'use client';

import { useEffect, useRef, useState } from 'react';
import { ArrowLeftRight, Search } from 'lucide-react';
import { t } from '../../../../i18n/t.mjs';
import { localBaseUrl, localChoice, localSource } from '../../../../lib/config/routing/local-models.mjs';
import { Button, Input, Modal } from '../../console-ui';
import type { RoutingController } from '../use-routing-config';

export function DefaultPicker({ routing, disabled, onModels }: { routing: RoutingController; disabled: boolean; onModels: () => void }) {
  const { editable, targets, managementModels, chatDefault } = routing;
  const [mode, setMode] = useState<'catalog' | 'local' | null>(null);
  const [query, setQuery] = useState('');
  const [selected, setSelected] = useState('');
  const [ids, setIds] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const request = useRef<AbortController | null>(null);
  const search = useRef<HTMLInputElement>(null);
  useEffect(() => () => request.current?.abort(), []);

  const source = editable && !routing.dirty && localSource(editable, managementModels);
  const local = mode === 'local';
  const current = chatDefault.active;
  const options = local ? ids.map(id => ({ id, label: id, provider: 'magpie', upstreamModel: id })) : targets;
  const keyword = query.trim().toLowerCase();
  const matches = options.filter(item => [item.label, item.provider, item.upstreamModel, item.id]
    .some(field => field?.toLowerCase().includes(keyword)));
  const canChoose = selected && matches.some(item => item.id === selected) &&
    (local ? !!source : selected !== current) && !disabled;

  function open(next: typeof mode) {
    request.current?.abort();
    setMode(next);
    setQuery('');
    setSelected(next === 'catalog' ? current : '');
    setIds([]);
    setError('');
    setLoading(false);
  }

  async function readLocal() {
    open('local');
    const controller = new AbortController();
    request.current = controller;
    setLoading(true);
    try {
      const response = await fetch('/api/model-routing/models/local', { signal: controller.signal, cache: 'no-store' });
      const body = await response.json();
      if (controller.signal.aborted) return;
      if (!response.ok || !Array.isArray(body.models)) {
        setError(body.error === 'auth' ? t("Magpie 需要密钥，请在供应商页面配置。") : t("读取失败，请确认 Magpie 已启动后重试。"));
        return;
      }
      const known = new Set(managementModels.filter(item => item.provider === 'magpie').map(item => item.upstreamModel));
      const available = body.models.filter((id: string) => !known.has(id));
      setIds(available);
      if (!available.length) setError(body.models.length ? t("目录中已有全部本机模型。") : t("Magpie 没有返回模型，请检查本机服务。"));
    } catch {
      if (!controller.signal.aborted) setError(t("读取失败，请确认 Magpie 已启动后重试。"));
    } finally {
      if (!controller.signal.aborted) setLoading(false);
    }
  }

  function choose() {
    if (!canChoose || !editable) return;
    if (local) {
      const { model, target } = localChoice(selected, managementModels);
      routing.setEditable({
        ...editable, providers: editable.providers.length ? editable.providers : [source],
        customModels: [...editable.customModels, model], activeModel: target,
      });
    } else {
      chatDefault.choose(selected);
    }
    open(null);
  }

  const canSwitch = targets.some(item => item.id !== current);
  if (!canSwitch && !source) return targets.length ? (
    <Button size="sm" variant="outline" disabled={disabled} onClick={onModels}>{t("添加其他模型")}</Button>
  ) : null;
  return <>
    <Button size="sm" disabled={disabled} onClick={() => canSwitch ? open('catalog') : void readLocal()}>
      <ArrowLeftRight size={14} />
      {canSwitch ? t("切换模型") : targets.length ? t("从 Magpie 添加模型") : t("读取本机模型")}
    </Button>
    <Modal open={!!mode} initialFocus={search} onOpenChange={value => { if (!value) open(null); }}
      title={local ? t("从 Magpie 选择模型") : t("切换普通对话模型")}
      description={local ? t("只读取 {url} 的模型列表。按 OpenAI Chat 添加所选模型，不发送对话。", { url: localBaseUrl })
        : t("只改变普通对话默认值。客户端指定的模型和角色规则保持不变。")}>
      <div className="space-y-3">
        {loading ? <p role="status" className="text-sm">{t("正在读取模型列表…")}</p> :
          error ? <div className="flex flex-wrap items-center gap-3 text-sm">
            <span role="alert">{error}</span>
            <Button size="sm" variant="outline" onClick={() => void readLocal()}>{t("重试")}</Button>
          </div> : <>
            <div className="relative">
              <Search size={15} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-rex-text-muted" />
              <Input ref={search} type="search" className="pl-9" value={query}
                aria-label={t("搜索模型或供应商")} placeholder={t("搜索模型或供应商")}
                onChange={event => { setQuery(event.target.value); setSelected(''); }} />
            </div>
            <div role="radiogroup" aria-label={t("可选模型")} className="max-h-[40dvh] divide-y divide-rex-border overflow-y-auto rounded-rex-md border border-rex-border">
              {!matches.length && <p className="p-4 text-sm text-rex-text-muted">{t("没有匹配的模型，试试其他关键词。")}</p>}
              {matches.map(item => <label key={item.id} className="flex cursor-pointer items-center gap-3 px-3 py-2.5 hover:bg-rex-panel has-checked:bg-rex-cyan/10">
                <input type="radio" name="chat-target" checked={selected === item.id} className="size-4 shrink-0 accent-rex-cyan"
                  onChange={() => setSelected(item.id)} />
                <span className="min-w-0 flex-1 break-all">
                  <span className="block text-sm font-medium">{item.label}</span>
                  <span className="block text-xs text-rex-text-muted">{[item.provider, item.upstreamModel !== item.label && item.upstreamModel].filter(Boolean).join(' · ')}</span>
                </span>
                {!local && item.id === current && <span className="text-xs text-rex-cyan">{t("当前选择")}</span>}
              </label>)}
            </div>
          </>}
        {source && canSwitch && <Button variant="ghost" size="sm" onClick={() => local ? open('catalog') : void readLocal()}>
          {local ? t("返回已配置模型") : t("从 Magpie 添加模型")}
        </Button>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="outline" onClick={() => open(null)}>{t("取消")}</Button>
          <Button disabled={!canChoose} onClick={choose}>{local ? t("加入草稿并设为默认") : t("确认选择")}</Button>
        </div>
      </div>
    </Modal>
  </>;
}
