'use client';

import { ArrowRight, Circle, Plug, Sparkles, Wrench } from 'lucide-react';
import { t } from '../../../i18n/t.mjs';
import { NON_CLIENT_HOSTS, type ConsoleFacts } from '../../../lib/console-facts';
import type { NavId } from '../../../lib/console-navigation';
import { Badge, Button, Panel } from '../console-ui';

type ResourceOnboardingProps = {
  facts: ConsoleFacts;
  navigate: (view: NavId, sub?: string) => void;
};

const STEPS = [
  { key: 'client', icon: Sparkles, view: 'tools' as NavId, sub: undefined, label: 'resources.setup.client.title', body: 'resources.setup.client.body', action: 'resources.setup.client.action' },
  { key: 'mcp', icon: Plug, view: 'mcp' as NavId, sub: 'mcp', label: 'resources.setup.mcp.title', body: 'resources.setup.mcp.body', action: 'resources.setup.mcp.action' },
  { key: 'skills', icon: Wrench, view: 'mcp' as NavId, sub: 'skills', label: 'resources.setup.skills.title', body: 'resources.setup.skills.body', action: 'resources.setup.skills.action' },
] as const;

export function ResourceOnboarding({ facts, navigate }: ResourceOnboardingProps) {
  const installedClients = facts.clients.filter((client) => !NON_CLIENT_HOSTS.has(client.clientId) && client.agent.state === 'installed');
  const hasClient = installedClients.length > 0;

  return (
    <Panel className="mb-6 border-rex-cyan/35 bg-[linear-gradient(120deg,rgba(34,211,238,.09),transparent_58%),var(--color-rex-bg)] p-5 sm:p-6">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="max-w-2xl">
          <div className="mb-2 flex items-center gap-2 text-xs font-medium text-rex-cyan"><Sparkles size={15} />{t('resources.setup.eyebrow')}</div>
          <h2 className="text-lg font-semibold tracking-tight">{t('resources.setup.title')}</h2>
          <p className="mt-2 text-xs leading-6 text-rex-text-muted">{t('resources.setup.description')}</p>
        </div>
        <Badge tone={hasClient ? 'ok' : 'warn'}>{hasClient ? t('resources.setup.client.detected', { count: installedClients.length }) : t('resources.setup.client.missing')}</Badge>
      </div>
      <ol className="mt-5 grid gap-3 lg:grid-cols-3">
        {STEPS.map((step, index) => {
          const Icon = step.icon;
          return (
            <li key={step.key} className="flex min-h-[156px] flex-col rounded-rex-md border border-rex-border bg-rex-panel/45 p-4">
              <div className="flex items-center gap-2 text-xs text-rex-text-muted">
                <Circle size={15} className="text-rex-cyan" />
                <span>{t('resources.setup.step', { count: index + 1 })}</span>
                <Icon size={15} className="ml-auto text-rex-cyan" />
              </div>
              <h3 className="mt-3 text-sm font-semibold">{t(step.label)}</h3>
              <p className="mt-1 flex-1 text-xs leading-5 text-rex-text-muted">{t(step.body)}</p>
              <Button size="sm" className="mt-3 w-fit" onClick={() => navigate(step.view, step.sub)}>
                {t(step.action)} <ArrowRight size={13} />
              </Button>
            </li>
          );
        })}
      </ol>
      <p className="mt-4 border-t border-rex-border/70 pt-3 text-[11px] leading-5 text-rex-text-muted">{t('resources.setup.subagents.note')}</p>
    </Panel>
  );
}
