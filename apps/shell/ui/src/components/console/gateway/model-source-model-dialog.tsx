'use client';

import { t } from '../../../i18n/t.mjs';
import { useRef, useState } from 'react';
import { Button, Field, InlineFeedback, Input, Modal, Select, type Feedback } from '../console-ui';
import type { CustomModel, RoutingProvider } from '../model-routing/use-routing-config';
import { ModelSourceProtocols } from './model-source-protocols';
import { modelBindingId } from '../../../lib/config/model-routing.mjs';

const EMPTY_MODEL: CustomModel = { id: '', upstreamModel: '', label: '', protocols: ['openai-chat'], provider: '' };

export function ModelSourceModelDialog({
  initialValue,
  providerId,
  providers,
  modelIds,
  onSubmit,
  onClose,
}: {
  initialValue?: CustomModel;
  providerId?: string;
  providers: RoutingProvider[];
  modelIds: string[];
  onSubmit: (next: CustomModel) => void;
  onClose: () => void;
}) {
  const [model, setModel] = useState(() => {
    const parent = providers.find((provider) => provider.id === providerId) ?? providers[0];
    return structuredClone(initialValue
      ? { ...initialValue, upstreamModel: initialValue.upstreamModel ?? initialValue.id }
      : { ...EMPTY_MODEL, provider: parent?.id || '', protocols: parent?.protocols.slice(0, 1) || [] });
  });
  const [error, setError] = useState<Feedback | null>(null);
  const initialFocus = useRef<HTMLInputElement>(null);
  const editingId = initialValue?.id || '';
  const tiers = [
    ['input', t("输入单价")], ['output', t("输出单价")],
    ['cached', t("缓存读取单价")], ['cacheWrite', t("缓存写入单价")],
  ] as const;
  const [prices, setPrices] = useState<Record<string, string>>(() => Object.fromEntries(
    tiers.map(([key]) => [key, String(initialValue?.pricingUsdPerMillion?.[key] ?? '')]),
  ));

  function submit() {
    const priced = Object.values(prices).some(v => v !== '');
    if (priced && (!prices.input || !prices.output || Object.values(prices).some(v =>
      v !== '' && (!Number.isFinite(Number(v)) || Number(v) < 0 || Number(v) > 1e9)))) {
      setError({ text: t("请同时填写输入和输出单价，价格不能为负。"), tone: 'error' });
      return;
    }
    const next = {
      ...model,
      pricingUsdPerMillion: priced ? {
        input: Number(prices.input), output: Number(prices.output),
        ...(prices.cached !== '' ? { cached: Number(prices.cached) } : {}),
        ...(prices.cacheWrite !== '' ? { cacheWrite: Number(prices.cacheWrite) } : {}),
      } : initialValue?.pricingUsdPerMillion ? null : undefined,
      id: model.id.trim().toLowerCase() || modelBindingId(model.provider, model.upstreamModel, modelIds),
      upstreamModel: (model.upstreamModel || '').trim(),
      label: model.label.trim() || (model.upstreamModel || '').trim(),
      provider: model.provider.trim().toLowerCase(),
    };
    const provider = providers.find((item) => item.id === next.provider);
    const message = !next.upstreamModel
      ? t("请填写真实上游模型 ID，大小写需与上游一致。")
      : !editingId && modelIds.includes(next.id)
        ? t("这个模型标识已在目录中，请勿重复添加。")
        : !providers.some((item) => item.id === next.provider)
          ? t("请选择已配置的供应商。")
          : !next.protocols.length
            ? t("至少选择一种协议。")
            : !next.protocols.some((protocol) => provider?.protocols.includes(protocol))
              ? t("模型与供应商必须至少有一种共同协议。")
            : '';
    if (message) {
      setError({ text: message, tone: 'error' });
      return;
    }
    onSubmit(next);
  }

  return (
    <Modal
      open
      onOpenChange={(open) => {
        if (!open) onClose();
      }}
      title={editingId ? t("编辑自定义模型") : t("添加自定义模型")}
      description={t("模型加入当前供应商的草稿。真实上游 ID 保留大小写；添加不代表生成已验证。")}
      initialFocus={initialFocus}
    >
      <form
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
        className="space-y-4"
      >
        {!editingId && providerId && <Field label={t("所属供应商")}><Input aria-label={t("所属供应商")} value={model.provider} disabled /></Field>}
        <Field label={t("真实上游模型 ID")} hint={t("填写 API 接受的完整 ID，保留原始大小写与路径，不是显示名称。")}>
          <Input
            ref={initialFocus}
            aria-label={t("真实上游模型 ID")}
            value={model.upstreamModel || ''}
            onChange={(event) => setModel({ ...model, upstreamModel: event.target.value })}
            placeholder={t("例如 org/Model-Instruct")}
          />
        </Field>
        <Field label={t("本地路由标识")} hint={t("留空自动生成「供应商/模型」唯一标识；保存后保持稳定。")}>
          <Input
            aria-label={t("模型标识")}
            disabled={!!editingId}
            value={model.id}
            onChange={(event) => setModel({ ...model, id: event.target.value })}
            placeholder={modelBindingId(model.provider, model.upstreamModel || 'model', modelIds)}
          />
        </Field>
        <Field label={t("显示名称")}>
          <Input
            aria-label={t("模型显示名称")}
            value={model.label}
            onChange={(event) => setModel({ ...model, label: event.target.value })}
            placeholder={t("留空使用真实上游 ID")}
          />
        </Field>
        {(!!editingId || !providerId) && <Field label={t("所属供应商")} hint={editingId ? t("切换后模型会移入该供应商，本地路由标识保持不变。") : undefined}>
          <Select
            aria-label={t("模型供应商")}
            value={model.provider}
            onValueChange={(value) => setModel({ ...model, provider: value })}
            options={providers.map((item) => ({ value: item.id, label: item.id }))}
          />
        </Field>}
        <ModelSourceProtocols
          value={model.protocols}
          available={initialValue?.protocols}
          onChange={(protocols) => setModel({ ...model, protocols })}
        />
        <details className="rounded-none border border-[var(--rw-grid,var(--color-rex-border))] bg-[var(--rw-surface,var(--color-rex-bg))] p-3 text-xs" open={!!initialValue?.pricingUsdPerMillion || !!error}>
          <summary className="cursor-pointer font-medium">{t("计价设置 · 美元 / 百万 Token")}</summary>
          <p className="my-3 leading-5 text-rex-text-muted">{t("全部留空不计价。缓存单价留空时按输入单价计算。保存后重启网关生效。")}</p>
          <div className="grid grid-cols-2 gap-3">
            {tiers.map(([key, label]) => (
              <Field key={key} label={label}>
                <Input aria-label={label} type="number" min="0" max="1000000000" step="any"
                  value={prices[key]} onChange={event => setPrices({ ...prices, [key]: event.target.value })} />
              </Field>
            ))}
          </div>
        </details>
        <label className="flex items-center gap-2 text-xs">
          <input type="checkbox" className="accent-rex-cyan focus-visible:outline-2 focus-visible:outline-rex-cyan" checked={model.enabled !== false} onChange={(event) => setModel({ ...model, enabled: event.target.checked })} />
          
          {t("启用此模型")}
        </label>
        <InlineFeedback feedback={error} />
        <div className="sticky bottom-0 flex justify-end gap-2 border-t border-rex-border bg-rex-bg pt-4">
          <Button type="button" variant="outline" onClick={onClose}>
            
            {t("取消")}
          </Button>
          <Button type="submit">{t("加入草稿")}</Button>
        </div>
      </form>
    </Modal>
  );
}
