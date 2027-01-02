'use client';

import { t } from '../../../i18n/t.mjs';
import { useState } from 'react';
import { Badge, Button, Panel, SmallTitle } from '../console-ui';
import { IntentRoutingSection } from './intent-routing-section';
import { ROLES } from './labels';
import type { RoutingController } from './use-routing-config';
import { AssignmentRow } from './policy/assignment-list';
import { AssignmentEditor, taskLabel, type EditTarget } from './policy/assignment-editor';
import { ClientExceptions } from './policy/client-exceptions';
import { PolicyTools } from './policy/policy-tools';
import { GroupsSection } from './groups/groups-section';

const TASKS = [
  { id: 'defaults', name: t("默认分配"), hint: t("先设置普通对话用哪个模型。只有需要单独指定时，再调整角色或客户端。") },
  { id: 'clients', name: t("客户端例外"), hint: t("只为某个客户端指定不同的模型，其他客户端不受影响。") },
  { id: 'intent', name: t("意图分流"), hint: t("根据对话内容选择模型。启用后可能产生额外的分类费用。") },
  { id: 'groups', name: t("模型组"), hint: t("把多个模型放进一组，选择分配方式，再将这个组设为目标。") },
] as const;

export function RoutingConfigPanel({ routing, onOpenSources }: { routing: RoutingController; onOpenSources?: () => void }) {
  const [task, setTask] = useState<(typeof TASKS)[number]>(TASKS[0]);
  const [editing, setEditing] = useState<EditTarget | null>(null);
  const { editable, models, setEditable } = routing;
  if (!editable) return null;
  const roles = [...new Set([...ROLES, ...Object.keys(editable.matrix.default), ...Object.values(editable.matrix.clients).flatMap(Object.keys)])];
  function setModel(role: string, value: string, clientId?: string) {
    if (!role && !clientId) return routing.chatDefault.choose(value);
    setEditable((previous) => {
      if (!previous) return previous;
      if (!role && clientId) {
        const clientDefaults = { ...previous.clientDefaults };
        if (value) clientDefaults[clientId] = value;
        else delete clientDefaults[clientId];
        return { ...previous, clientDefaults };
      }
      const assignments = { ...(clientId ? previous.matrix.clients[clientId] : previous.matrix.default) };
      if (value) assignments[role] = value;
      else delete assignments[role];
      const matrix = clientId ? { ...previous.matrix, clients: { ...previous.matrix.clients, [clientId]: assignments } } : { ...previous.matrix, default: assignments };
      return { ...previous, matrix };
    });
  }
  return <div className="space-y-5">
    <div className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0">
        <h2 className="text-lg font-semibold tracking-tight">{t("模型分配")}</h2>
        <p className="mt-1 text-xs leading-6 text-rex-text-muted">{task.hint}</p>
      </div>
      <PolicyTools routing={routing} />
    </div>
    <nav aria-label={t("模型分配任务")} className="grid grid-cols-2 gap-1 rounded-rex-md border border-rex-border bg-rex-panel/50 p-1 sm:grid-cols-4">
      {TASKS.map(item => (
        <button key={item.id} type="button" aria-current={task.id === item.id ? 'page' : undefined}
          onClick={() => setTask(item)}
          className={`min-h-11 min-w-0 cursor-pointer rounded-rex-sm px-2 py-2 text-sm font-medium focus-visible:outline-2 focus-visible:outline-rex-cyan ${task.id === item.id ? 'bg-rex-bg text-rex-cyan shadow-sm' : 'text-rex-text-muted hover:bg-rex-bg/60'}`}>
          {item.name}
          {item.id === 'intent' && <span aria-hidden="true" className="ml-1 text-[10px] text-rex-text-muted">{t("可选")}</span>}
        </button>
      ))}
    </nav>
    {models.length === 0 && <Panel className="border-rex-orange/30 p-5">
      <h3 className="text-sm font-semibold">{t("尚无可路由模型")}</h3>
      <p className="mt-2 text-xs leading-6 text-rex-text-muted">{t("请先在「供应商与模型」添加来源，再发现模型或手动填写真实上游 ID。")}</p>
      {onOpenSources && <Button size="sm" className="mt-3" onClick={onOpenSources}>{t("去供应商与模型")}</Button>}
    </Panel>}
    <div hidden={task.id !== 'defaults'}>
      <Panel className="p-5 sm:p-6">
        <SmallTitle action={<Badge tone="neutral">{t("配置推演")}</Badge>}>{t("默认分配")}</SmallTitle>
        <p className="mb-5 text-xs leading-6 text-rex-text-muted">{t("这里预览的是当前配置。保存并让网关加载后，可在请求记录中查看实际使用的模型。")}</p>
        <ul aria-label={t("全局默认分配")} className="divide-y divide-rex-border">
          {['', ...roles].map((role) => <AssignmentRow key={role} label={taskLabel(role)} preview={routing.policyPreview(role)} models={models} disabled={models.length === 0 && !(role ? editable.matrix.default[role] : editable.activeModel)} onEdit={() => setEditing({ role })} />)}
        </ul>
      </Panel>
    </div>
    <div hidden={task.id !== 'clients'}><ClientExceptions routing={routing} roles={roles} onEdit={setEditing} /></div>
    <div hidden={task.id !== 'intent'}><IntentRoutingSection value={editable.intentRouting} models={models} targets={routing.targets} onChange={(intentRouting) => setEditable((previous) => previous ? { ...previous, intentRouting } : previous)} /></div>
    <div hidden={task.id !== 'groups'}><GroupsSection routing={routing} /></div>
    <details className="rounded-rex-md border border-rex-border px-4 py-3 text-xs">
      <summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-rex-cyan">{t("规则与生效范围")}</summary>
      <div className="mt-3 space-y-2 leading-6 text-rex-text-muted">
        <p>{t("普通对话：若已有空角色默认 / 无角色任务规则，先取其中首选，再尝试客户端普通对话例外 → 规则回落 → 全局普通对话默认。未配置这些旧规则时，客户端例外直接继承全局默认；不隐式使用 general 规则。未显式选择模型组且只有一个合资格模型时可直接使用，多模型不猜选目录第一项。")}</p>
        <p>{t("角色任务：运行环境覆盖 → 客户端角色例外 → 全局角色指定 → 角色默认 / 任务规则。只取最高层首选；首选失效后走任务规则的回落列表，再尝试普通对话全局默认，不重新逐层继承。")}</p>
        <p>{t("意图分流仅处理未指定角色的普通对话，将分类目标置于候选前面。候选仍需启用且显式绑定，模型与供应商需有兼容协议；网关按请求协议翻译。凭据缺失或上游失败不承诺自动换模型或生成成功。")}</p>
        <p>{t("选择 Auto 会交给路由规则决定。恢复继承会移除单独设置。模型组预览按成员顺序展示，实际选择还取决于组策略和模型可用性。")}</p>
        <p>{t("此处推演不读取运行环境覆盖、凭据或额度。保存只写磁盘，运行中的网关需要重启加载；实际选择请查看请求记录。")}</p>
      </div>
    </details>
    {editing && <AssignmentEditor key={`${editing.clientId || 'global'}:${editing.role}:${editing.restore}`} target={editing} roles={roles} routing={routing} onClose={() => setEditing(null)} onCommit={setModel} />}
  </div>;
}
