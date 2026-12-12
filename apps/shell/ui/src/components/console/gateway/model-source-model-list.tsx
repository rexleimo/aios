'use client';

import { t } from '../../../i18n/t.mjs';
import { Pencil, Trash2 } from 'lucide-react';
import { Badge, Button } from '../console-ui';
import type { ModelOption } from '../model-routing/intent-routing-section';
import type { RoutingController } from '../model-routing/use-routing-config';

export const SOURCE_LABEL: Record<string, string> = { curated: t("显式绑定"), discovered: t("发现"), custom: t("自定义") };

export function ModelSourceModelList({ models, providerId, chatDefault, onEdit, onRemove }: {
  models: ModelOption[];
  chatDefault: RoutingController['chatDefault'];
  providerId: string;
  onEdit: (id: string) => void;
  onRemove: (id: string) => void;
}) {
  return (
    <ul aria-label={t("{providerId} 模型", { providerId: providerId })} className="min-w-0 divide-y divide-rex-border border-t border-rex-border lg:max-h-[560px] lg:overflow-y-auto">
      {models.map((model) => {
        const ref = chatDefault.choices.get(model.id);
        return (
          <li key={model.id} className="grid min-w-0 grid-cols-[minmax(0,1fr)_auto] gap-x-3 gap-y-2 px-4 py-4 hover:bg-rex-panel/40 sm:px-5 xl:grid-cols-[minmax(0,1fr)_minmax(120px,auto)_auto]">
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-2">
                <p className="break-all text-sm font-medium">{model.label}</p>
                {ref && ref === chatDefault.active && <Badge tone="info">{t("默认模型")}</Badge>}
                {model.enabled === false && <Badge tone="neutral">{t("已停用")}</Badge>}
              </div>
              <p className="mt-1 break-all font-rex-mono text-[11px] leading-5 text-rex-text-muted">{model.upstreamModel || model.id}</p>
              {model.upstreamModel && model.upstreamModel !== model.id && <p className="mt-0.5 break-all text-[10px] leading-5 text-rex-text-muted">{t("路由标识")} <span className="font-rex-mono">{model.id}</span></p>}
            </div>
            <div className="col-span-2 col-start-1 row-start-2 flex min-w-0 flex-wrap items-center gap-x-3 gap-y-1 text-[11px] leading-5 text-rex-text-muted xl:col-span-1 xl:col-start-2 xl:row-start-1 xl:justify-end">
              <span className="break-all">{model.protocols.join(' / ') || t("未声明协议")}</span>
              <Badge tone={model.source === 'custom' ? 'info' : 'neutral'}>{SOURCE_LABEL[model.source || 'curated'] || model.source}</Badge>
            </div>
            <div className="col-start-2 row-start-1 flex flex-col items-end gap-1 sm:flex-row sm:items-center sm:justify-end xl:col-start-3">
              {ref && ref !== chatDefault.active && (
                <Button size="sm" variant="outline" aria-label={t("将 {model} 设为默认", { model: model.label })} onClick={() => chatDefault.choose(ref)}>
                  {t("设为默认")}
                </Button>
              )}
              {model.source === 'custom' && (
                <div className="flex">
                  <Button size="icon" variant="ghost" aria-label={t("编辑模型 {value0}", { value0: model.id })} onClick={() => onEdit(model.id)}><Pencil size={13} /></Button>
                  <Button size="icon" variant="ghost" aria-label={t("移除模型 {value0}", { value0: model.id })} onClick={() => onRemove(model.id)}><Trash2 size={13} /></Button>
                </div>
              )}
            </div>
          </li>
        );
      })}
    </ul>
  );
}
