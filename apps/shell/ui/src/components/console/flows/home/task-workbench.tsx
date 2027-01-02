'use client';

import { useEffect, useState } from 'react';
import { ArrowRight, Check, Clipboard, Circle, HelpCircle, Sparkles } from 'lucide-react';
import { useT } from '../../../../i18n/provider';
import { NON_CLIENT_HOSTS, type ConsoleFacts } from '../../../../lib/console-facts';
import type { NavId } from '../../../../lib/console-navigation';
import { deriveSetupGuide } from '../../../../lib/gateway-setup-guide.mjs';
import { Badge, Button, Panel } from '../../console-ui';
import { deriveHomeChecklist } from './home-checklist.mjs';

type Props = {
  facts: ConsoleFacts;
  navigate: (view: NavId, sub?: string) => void;
  active: boolean;
};

const QUICK_LINKS = [
  { key: 'memory', view: 'memory' as NavId },
  { key: 'routing', view: 'routing' as NavId },
  { key: 'resources', view: 'mcp' as NavId },
  { key: 'workflow', view: 'tools' as NavId },
] as const;

export function TaskWorkbench({ facts, navigate, active }: Props) {
  const t = useT();
  const [gatewayKind, setGatewayKind] = useState<string | undefined>();
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    void (async () => {
      try {
        const response = await fetch('/api/model-routing/gateway', { signal: controller.signal, cache: 'no-store' });
        if (!response.ok) {
          setGatewayKind('unknown');
          return;
        }
        setGatewayKind(deriveSetupGuide(await response.json()).kind);
      } catch (error) {
        if ((error as Error)?.name !== 'AbortError') setGatewayKind('unknown');
      }
    })();
    return () => controller.abort();
  }, [active]);

  const memoryCount = facts.projects.find((project) => project.current)?.memos ?? facts.memories.length;
  const clientCount = facts.clients.filter((client) => client.installed && !NON_CLIENT_HOSTS.has(client.clientId)).length;
  const checklist = deriveHomeChecklist({
    clients: facts.clients,
    nonClientHosts: NON_CLIENT_HOSTS,
    memoryCount,
    issueCount: facts.issues.length,
    resourceCount: facts.services.rows.length,
    resourcesLoaded: facts.services.loaded,
    gatewayKind,
  });

  async function copyPrompt() {
    try {
      await navigator.clipboard.writeText(t('home.resumePrompt'));
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1800);
    } catch {
      setCopied(false);
    }
  }

  return (
    <div className="space-y-5">
      <Panel className="overflow-hidden border-rex-cyan/30 bg-[linear-gradient(120deg,rgba(34,211,238,.10),transparent_46%),var(--color-rex-bg)] p-5 sm:p-7">
        <div className="flex flex-wrap items-start justify-between gap-5">
          <div className="max-w-2xl">
            <div className="mb-3 flex items-center gap-2 text-xs font-medium text-rex-cyan">
              <Sparkles size={15} />
              {t('home.workbenchLabel')}
            </div>
            <h2 className="font-rex-display text-2xl font-semibold tracking-tight sm:text-3xl">{t('home.resumeTitle')}</h2>
            <p className="mt-2 max-w-xl text-sm leading-6 text-rex-text-muted">{t('home.resumeDescription')}</p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button onClick={() => navigate('tools')}>
              {t('home.injectAios')}
              <ArrowRight size={15} />
            </Button>
            <Button variant="outline" onClick={() => void copyPrompt()}>
              <Clipboard size={15} />
              {copied ? t('home.copied') : t('home.copyPrompt')}
            </Button>
          </div>
        </div>
        <p className="mt-5 border-t border-rex-border/70 pt-4 font-rex-mono text-xs text-rex-text-body">{t('home.resumePrompt')}</p>
      </Panel>

      <Panel className="p-5 sm:p-6">
        <div className="mb-4 flex flex-wrap items-end justify-between gap-3">
          <div>
            <p className="text-[11px] font-medium tracking-[.1em] text-rex-text-muted">{t('home.nextEyebrow')}</p>
            <h2 className="mt-1 text-lg font-semibold tracking-tight">{t('home.nextTitle')}</h2>
          </div>
          <Badge tone={checklist.doneCount === checklist.total ? 'ok' : 'info'}>
            {t('home.guide.progress', { done: checklist.doneCount, total: checklist.total })}
          </Badge>
        </div>
        <ol className="grid gap-2 sm:grid-cols-2">
          {checklist.steps.map((step) => {
            const count = step.key === 'client' ? clientCount : step.key === 'memory' ? memoryCount : step.key === 'resources' ? facts.issues.length : null;
            const stateLabel = step.state === 'unknown' ? t('home.state.unknown') : t('home.state.observed');
            const copyKey = step.key === 'resources' && facts.services.loaded && facts.services.rows.length === 0 && step.state === 'todo'
              ? 'home.guide.step.resources.empty'
              : `home.guide.step.${step.key}.${step.state}`;
            return (
              <li key={step.key} className="group flex min-h-[92px] items-start gap-3 rounded-rex-md border border-rex-border bg-rex-panel/35 p-4 transition-colors hover:border-rex-cyan/50">
                {step.state === 'done' ? <Check className="mt-0.5 shrink-0 text-rex-green" size={17} /> : step.state === 'unknown' ? <HelpCircle className="mt-0.5 shrink-0 text-rex-text-muted" size={17} /> : <Circle className="mt-0.5 shrink-0 text-rex-cyan" size={17} />}
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <h3 className="text-sm font-semibold">{t(`home.guide.step.${step.key}.title`)}</h3>
                    <span className="text-[10px] font-medium text-rex-text-muted">{stateLabel}</span>
                  </div>
                  <p className="mt-1 text-xs leading-5 text-rex-text-muted">
                    {t(copyKey, { count: count ?? 0 })}
                  </p>
                  <button type="button" onClick={() => navigate(step.view as NavId)} className="mt-2 inline-flex items-center gap-1 text-xs font-medium text-rex-cyan focus-visible:outline-2 focus-visible:outline-rex-cyan">
                    {t(step.state === 'done' ? 'home.guide.view' : 'home.guide.go')} <ArrowRight size={13} />
                  </button>
                </div>
                {count !== null && <span className="shrink-0 text-right"><strong className="block font-rex-display text-2xl tabular-nums">{count}</strong><span className="text-[10px] text-rex-text-muted">{stateLabel}</span></span>}
              </li>
            );
          })}
        </ol>
      </Panel>

      <nav aria-label={t('home.quickLinks')} className="flex flex-wrap items-center gap-x-5 gap-y-2 border-t border-rex-border pt-4">
        {QUICK_LINKS.map((item) => (
          <button key={item.key} type="button" onClick={() => navigate(item.view)} className="inline-flex items-center gap-1 text-xs font-medium text-rex-cyan hover:underline focus-visible:outline-2 focus-visible:outline-rex-cyan">
            <span>{t(`home.cap.${item.key}.cta`)}</span>
            <ArrowRight size={15} className="shrink-0 text-rex-cyan" />
          </button>
        ))}
      </nav>
    </div>
  );
}
