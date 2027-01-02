'use client';

import { useT } from '../../i18n/provider';
import { clientLabel, landingTokenLabel, LANDING_TOKEN_EXPLANATION, type ConsoleFacts } from '../../lib/console-facts';
import type { NavId } from '../../lib/console-navigation';
import { Badge, Button, Heading, Panel, SmallTitle } from './console-ui';
import { ClientManagement } from './clients/client-management';
import { ClientIntegration } from './clients/client-integration';
import { TaskWorkbench } from './flows/home/task-workbench';
import { SectionHeader } from '../ui/section-shell';
import { useClientManagement } from './clients/use-client-management';

export function HomeWorkspace({
  facts,
  navigate,
  active,
}: {
  facts: ConsoleFacts;
  navigate: (view: NavId, sub?: string) => void;
  active: boolean;
}) {
  const t = useT();
  return (
    <div className="space-y-6">
      <SectionHeader
        eyebrow={t('home.eyebrow')}
        title={t('home.workspaceTitle')}
        description={t('home.workspaceDescription')}
      />
      {facts.degraded.length > 0 && <p role="alert" className="mb-5 text-xs leading-5 text-rex-danger">{t('home.degradedCount', { count: facts.degraded.length })} · {t('home.degradedTitle')}</p>}
      <TaskWorkbench facts={facts} navigate={navigate} active={active} />
    </div>
  );
}

export function ToolsWorkspace({
  facts,
  onMcp,
  navigate,
  sub = 'list',
}: {
  facts: ConsoleFacts;
  onMcp: () => void;
  navigate: (view: NavId, sub?: string) => void;
  sub?: string;
}) {
  const t = useT();
  return (
    <>
      {sub === 'list' ? <ClientManagement facts={facts} onDetails={(id) => navigate('tools', id)} /> : <><SectionHeader eyebrow={t('console.eyebrow.clients')} title={clientLabel(sub).name} description={t('home.detailsDesc')} /><ClientDetail facts={facts} clientId={sub} onMcp={onMcp} onBack={() => navigate('tools')} /></>}
    </>
  );
}

function ClientDetail({ facts, clientId, onMcp, onBack }: { facts: ConsoleFacts; clientId: string; onMcp: () => void; onBack: () => void }) {
  const t = useT();
  const state = useClientManagement();
  const client = facts.clients.find((entry) => entry.clientId === clientId);
  const installation = state.installations.find((entry) => entry.id === clientId);
  if (!client) return null;
  return (
    <Panel className="max-w-3xl p-6">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div><h2 className="text-lg font-semibold">{clientLabel(clientId).name}</h2><p className="mt-1 text-xs text-rex-text-muted">{t('home.detailsDesc')}</p></div>
        <div className="flex flex-wrap justify-end gap-2">
          {client.agent.state === 'installed' && <ClientIntegration client={clientId} available onDone={() => window.location.reload()} />}
          <Button variant="outline" onClick={onMcp}>{t('home.openMcp')}</Button>
          <Button variant="ghost" onClick={onBack}>{t('返回客户端列表')}</Button>
        </div>
      </div>
      <dl className="mt-6 grid gap-3 text-sm sm:grid-cols-[150px_minmax(0,1fr)]">
        <dt className="text-rex-text-muted">{t('home.configLanding')}</dt><dd>{client.scopes.length} · {client.scopes.map((entry) => entry.scope).join(', ') || t('home.noneHere')}</dd>
        <dt className="text-rex-text-muted">{t('home.configFile')}</dt><dd className="break-all">{client.configFiles.join('\n') || t('home.none')}</dd>
        <dt className="text-rex-text-muted">{t('home.serviceCount')}</dt><dd>{client.services} {t('shell.serviceInstances')}</dd>
        <dt className="text-rex-text-muted">{t('home.versionDetails')}</dt><dd>{installation?.version || t('home.versionNotRead')}</dd>
        <dt className="text-rex-text-muted">{t('home.landingCheck')}</dt>
        <dd><ul className="space-y-1">{client.landingTokens.map((entry) => <li key={entry.scope}>{entry.scope} · {landingTokenLabel(entry.token).label}<span className="block text-xs text-rex-text-muted">{entry.reason || LANDING_TOKEN_EXPLANATION[entry.token] || ''}</span></li>)}{client.landingTokens.length === 0 && <li>{t('home.noLanding')}</li>}</ul></dd>
      </dl>
    </Panel>
  );
}
