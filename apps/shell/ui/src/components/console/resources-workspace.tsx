'use client';

import { t } from '../../i18n/t.mjs';
import * as Tabs from '@radix-ui/react-tabs';
import { useEffect, useState } from 'react';
import type { ConsoleFacts } from '../../lib/console-facts';
import type { NavId } from '../../lib/console-navigation';
import { McpWorkspace } from './resources/mcp-workspace';
import { AgentsPanel } from './resources/agents-panel';
import { SkillsPanel } from './resources/skills-panel';
import { ResourceOnboarding } from './resources/resource-onboarding';

export function ResourcesWorkspace({ facts, sub = 'mcp', navigate }: { facts: ConsoleFacts; sub?: string; navigate?: (view: NavId, sub?: string) => void }) {
  const [visited, setVisited] = useState({ skills: sub === 'skills', subagents: sub === 'subagents' });
  const [localTab, setLocalTab] = useState(sub === 'skills' || sub === 'subagents' ? sub : 'mcp');
  const tab = sub === 'skills' || sub === 'subagents' ? sub : 'mcp';
  useEffect(() => {
    if (sub === 'skills' || sub === 'subagents') setVisited(current => ({ ...current, [sub]: true }));
  }, [sub]);
  return (
    <Tabs.Root value={navigate ? tab : localTab} onValueChange={value => {
      if (value === 'skills' || value === 'subagents') setVisited(current => ({ ...current, [value]: true }));
      setLocalTab(value);
      navigate?.('mcp', value);
    }}>
      <p className="mb-4 text-xs leading-5 text-rex-text-muted">{t('resources.intro')}</p>
      {navigate && <ResourceOnboarding facts={facts} navigate={navigate} />}
      <Tabs.List aria-label={t("资源库分类")} className="mb-6 flex gap-1 rounded-rex-lg border border-rex-border bg-rex-panel p-1">
        {[['mcp', 'MCP'], ['skills', 'Skills'], ['subagents', 'Subagents']].map(([value, label]) => (
          <Tabs.Trigger key={value} value={value} className="rounded-rex-sm px-4 py-2 text-sm text-rex-text-muted data-[state=active]:bg-rex-bg data-[state=active]:font-semibold data-[state=active]:text-rex-text focus-visible:outline-2 focus-visible:outline-rex-cyan">
            {label}
          </Tabs.Trigger>
        ))}
      </Tabs.List>
      <Tabs.Content value="mcp" forceMount className="data-[state=inactive]:hidden"><McpWorkspace facts={facts} navigate={navigate} /></Tabs.Content>
      <Tabs.Content value="skills" forceMount className="data-[state=inactive]:hidden">{visited.skills && <SkillsPanel navigate={navigate} />}</Tabs.Content>
      <Tabs.Content value="subagents" forceMount className="data-[state=inactive]:hidden">{visited.subagents && <AgentsPanel />}</Tabs.Content>
    </Tabs.Root>
  );
}
