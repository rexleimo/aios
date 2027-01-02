'use client';

import { t } from '../../i18n/t.mjs';
import { useState } from 'react';
import {
  ArrowRight,
  Check,
  RotateCcw,
  Save,
  ShieldCheck,
} from 'lucide-react';
import type { ConsoleFacts } from '../../lib/console-facts';
import type { NavId } from '../../lib/console-navigation';
import { Badge, Button, Heading, InlineFeedback, Loading, Modal, Panel } from './console-ui';
import { RecoveryNotice } from './recovery-notice';
import { AgentOverview, type LatestRequest } from './model-routing/agent-overview';
import { GatewayControl } from './model-routing/gateway-control';
import { ModelSourceSection } from './model-routing/model-source-section';
import { RoutingConfigPanel } from './model-routing/routing-config';
import { RequestHistory } from './gateway/request-history';
import { RoutingGraph } from './model-routing/routing-graph';
import { useRoutingConfig } from './model-routing/use-routing-config';
import { SectionDetails, SubNav } from '../ui/section-shell';

const SECTIONS = [
  { id: 'overview', label: t("运行总览") },
  { id: 'providers', label: t("供应商与模型") },
  { id: 'config', label: t("模型分配") },
  { id: 'requests', label: t("请求记录") },
] as const;
type Section = (typeof SECTIONS)[number]['id'];

export function GatewayWorkspace({
  facts,
  active,
  navigate,
  view = 'routing',
  sub,
}: {
  facts: ConsoleFacts;
  active: boolean;
  navigate: (view: NavId, sub?: string) => void;
  view?: NavId;
  sub?: string;
}) {
  const section: Section =
    sub === 'providers' || sub === 'requests' || sub === 'config'
      ? sub
      :
    view === 'routingConfig'
      ? 'config'
      : 'overview';
  const routing = useRoutingConfig();
  const [latest, setLatest] = useState<LatestRequest>();
  const [confirm, setConfirm] = useState<'discard' | 'reload' | null>(null);
  const [assignmentVisit, setAssignmentVisit] = useState(0);
  function openAssignment() {
    setAssignmentVisit(value => value + 1);
    selectSection('config');
  }
  const saving = routing.status === 'saving';

  function selectSection(next: Section) {
    navigate('routing', next === 'overview' ? undefined : next);
  }

  return (
    <div className="space-y-6">
      <Heading
        eyebrow={t('console.eyebrow.gateway')}
        title={t("模型网关")}
        description={t("查看最近一次请求，切换普通对话模型，或为客户端单独指定模型。")}
        actions={
          <Badge tone="info">
            <ShieldCheck size={12} />
            
            {t("本机控制台")}
          </Badge>
        }
      />

      <div className="@container">
        <div className="[&_nav]:mb-0 [&_nav]:grid [&_nav]:grid-cols-2 [&_nav]:gap-1 @md:[&_nav]:flex [&_button]:min-h-11 [&_button]:cursor-pointer [&_button]:text-sm [&_button[aria-current=page]]:bg-rex-cyan/10 [&_button[aria-current=page]]:font-semibold [&_button[aria-current=page]]:text-rex-cyan">
          <SubNav
            ariaLabel={t("网关工作区")}
            current={section}
            onNavigate={(next) => selectSection(next as Section)}
            items={SECTIONS.map((item) => ({ id: item.id, label: item.label, href: item.id === 'overview' ? '/routing' : item.id === 'config' ? '/routing/config' : `/routing/${item.id}` }))}
          />
        </div>
      </div>

      <div hidden={section !== 'overview'} className="space-y-6">
        <GatewayControl active={active && section === 'overview'} navigate={navigate} dirty={routing.dirty} onAssignment={openAssignment} routing={routing} latest={latest} />
        <AgentOverview
          onLatest={setLatest}
          clients={facts.clients}
          issues={[]}
          active={active && section === 'overview'}
          navigate={navigate}
          compact
        />
      </div>

      {(section === 'providers' || section === 'config') &&
        !routing.editable &&
        (routing.status === 'error' ? (
          <RecoveryNotice
            title={t('recovery.modelConfig.title')}
            message={t('recovery.modelConfig.message')}
            details={routing.error}
            onRetry={() => void routing.reload()}
          />
        ) : (
          <Loading label={t("正在读取网关配置…")} />
        ))}
      {routing.editable && (
        <fieldset
          disabled={saving || routing.status === 'loading'}
          className="min-w-0 space-y-6 disabled:opacity-70"
           hidden={section !== 'providers' && section !== 'config'}
        >
          <div hidden={section !== 'providers'}>
            <ModelSourceSection
              chatDefault={routing.chatDefault}
              onAssignment={openAssignment}
              models={routing.managementModels}
              customModels={routing.editable.customModels}
              providers={routing.editable.providers}
              onChangeCustomModels={(customModels) =>
                routing.setEditable((prev) => (prev ? { ...prev, customModels } : prev))
              }
              onChangeProviders={(providers) =>
                routing.setEditable((prev) => (prev ? { ...prev, providers } : prev))
              }
              onRefresh={routing.refreshModels}
              saving={saving}
              dirty={routing.dirty}
            />
          </div>
          <div hidden={section !== 'config'}>
            {routing.models.length === 0 && <Button className="mb-4" size="sm" onClick={() => selectSection('providers')}>{t("配置模型来源")}</Button>}
            <RoutingConfigPanel key={assignmentVisit} routing={routing} onOpenSources={() => selectSection('providers')} />
          </div>
        </fieldset>
      )}
      {section === 'requests' && <RequestHistory active={active} models={routing.models} onSetup={selectSection} />}

      {section === 'config' && <div className="min-h-[480px]"><RoutingGraph models={routing.models} /></div>}

      {routing.error && routing.editable && (
        <RecoveryNotice
          title={t('recovery.modelConfig.refreshTitle')}
          message={t('recovery.modelConfig.refreshMessage')}
          details={routing.error}
          onRetry={() => setConfirm('reload')}
        />
      )}

      {routing.editable && !(section === 'overview' && routing.chatDefault.onlyChange) &&
        (routing.dirty || section === 'providers' || section === 'config' || routing.feedback) && (
          <Panel className={`${routing.dirty ? 'sticky bottom-4 z-10' : ''} grid grid-cols-[auto_minmax(0,1fr)] items-start gap-3 border-rex-cyan/25 bg-rex-bg/95 p-4 shadow-lg backdrop-blur-sm sm:flex sm:flex-wrap sm:items-center`}>
            <span
              className={`grid size-8 shrink-0 place-items-center rounded-rex-sm ${routing.dirty ? 'bg-rex-cyan/10 text-rex-cyan' : 'bg-rex-panel text-rex-text-muted'}`}
            >
              {routing.dirty ? <Save size={15} /> : <Check size={15} />}
            </span>
            <div className="min-w-0 flex-1">
              <p className="text-xs font-semibold">
                {saving ? t("正在写入配置…") : routing.dirty ? t("有未保存的修改") : t("与已读取配置一致")}
              </p>
              {section !== 'overview' && <p className="mt-1 text-[11px] leading-5 text-rex-text-muted">{t("所有分区共用草稿；保存仅写入磁盘，运行中的网关需重启加载。")}</p>}
               {routing.dirty && <details className="mt-1 text-[11px] leading-5 text-rex-text-muted">
                 <summary className="cursor-pointer font-medium focus-visible:outline-2 focus-visible:outline-rex-cyan">{t("修改摘要（")}{routing.changes.length}  {t("项）")}</summary>
                 <ul className="mt-1 max-h-24 space-y-1 overflow-y-auto">{routing.changes.map((change) => <li key={change}>{change}</li>)}</ul>
               </details>}
              {routing.chatDefault.changed && (
                <p className="mt-1 break-all text-xs font-medium" role="status">
                  {routing.chatDefault.label
                    ? t("待保存的普通对话默认模型：{name}", { name: routing.chatDefault.label })
                    : routing.chatDefault.active ? t("所选默认模型不可用，请重新选择。") : t("保存后将清除普通对话的默认模型。")}
                </p>
              )}
              <InlineFeedback feedback={routing.dirty && routing.feedback?.tone === 'ok' ? null : routing.feedback} />
            </div>
            <div className="col-span-2 flex flex-wrap justify-end gap-2 sm:ml-auto">
              <Button
                size="sm"
                variant="ghost"
                disabled={saving}
                onClick={() => setConfirm('reload')}
                title={t("重新读取配置")}
                aria-label={t("重新读取配置")}
              >
                <RotateCcw size={14} />
                
                {!(section === 'overview' && routing.dirty) && t("重新读取")}
              </Button>
              {routing.dirty && (
                <Button size="sm" variant="outline" disabled={saving} onClick={() => setConfirm('discard')}>
                  
                  {t("放弃修改")}
                </Button>
              )}
              {!routing.dirty && routing.models.length > 0 && (section === 'providers' || section === 'config') && (
                <Button size="sm" variant="default" onClick={() => selectSection('overview')}>
                  {t("检查运行与接入")} <ArrowRight size={14} />
                </Button>
              )}
              <Button id="gateway-save-draft" size="sm" variant={routing.dirty ? 'default' : 'outline'} disabled={!routing.dirty || saving} onClick={() => void routing.save()}>
                <Save size={14} />
                {saving ? t("保存中…") : t("保存全部修改")}
              </Button>
            </div>
          </Panel>
        )}
      <SectionDetails>
        <p>{t("此处管理本机网关，注册表属于 Console 服务启动根。切换工作区只改变客户端事实的采集范围，不会切换为另一套网关。")}</p>
      </SectionDetails>
      <Modal
        open={confirm !== null}
        onOpenChange={(open) => {
          if (!open) setConfirm(null);
        }}
        title={confirm === 'reload' ? t("重新读取配置？") : t("放弃未保存的修改？")}
        description={
          confirm === 'reload'
            ? t("将读取磁盘上的最新配置。如有未保存修改，会被替换；这不会更改已保存的配置。")
            : t("供应商、模型和模型分配将恢复到最近一次读取的配置。此操作不会改写磁盘。")
        }
      >
        <div className="flex justify-end gap-2">
          <Button variant="outline" onClick={() => setConfirm(null)}>
            
            {t("继续编辑")}
          </Button>
          <Button
            variant={routing.dirty ? 'danger' : 'default'}
            onClick={() => {
              if (confirm === 'reload') void routing.reload();
              else routing.discard();
              setConfirm(null);
            }}
          >
            
            {t("确认")}{confirm === 'reload' ? t("重新读取") : t("放弃修改")}
          </Button>
        </div>
      </Modal>
    </div>
  );
}
