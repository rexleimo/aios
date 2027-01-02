import assert from 'node:assert/strict';
import fs from 'node:fs';
import test from 'node:test';

const read = (relative) => fs.readFileSync(new URL(`../${relative}`, import.meta.url), 'utf8');

test('resource installation gaps lead back to the Agent installation entry', () => {
  const workspace = read('src/components/console/resources-workspace.tsx');
  const mcp = read('src/components/console/resources/mcp-workspace.tsx');
  const skills = read('src/components/console/resources/skills-panel.tsx');
  assert.match(workspace, /<McpWorkspace facts=\{facts\} navigate=\{navigate\}/u);
  assert.match(workspace, /<SkillsPanel navigate=\{navigate\}/u);
  assert.match(mcp, /去安装 Agent/u);
  assert.match(skills, /去安装 Agent/u);
  assert.match(mcp, /navigate\('tools'\)/u);
  assert.match(skills, /navigate\('tools'\)/u);
});

test('model routing empty states expose source setup and missing-client actions', () => {
  const config = read('src/components/console/model-routing/routing-config.tsx');
  const workspace = read('src/components/console/gateway-workspace.tsx');
  const access = read('src/components/console/model-routing/agent-access-panel.tsx');
  assert.match(config, /onOpenSources/u);
  assert.match(config, /去供应商与模型/u);
  assert.match(workspace, /onOpenSources=\{\(\) => selectSection\('providers'\)\}/u);
  assert.match(access, /先安装一个支持的 Agent/u);
  assert.match(access, /去安装 Agent/u);
  assert.match(access, /onNavigate\('tools'\)/u);
});

test('memory empty and degraded states tell users how to continue', () => {
  const workspace = read('src/components/console/memory-workspace.tsx');
  const onboarding = read('src/components/console/flows/memory-onboarding.tsx');
  assert.match(workspace, /MemoryOnboarding/u);
  assert.match(onboarding, /memory\.onboarding\.action/u);
  assert.match(onboarding, /memory\.recovery\.title/u);
  assert.match(onboarding, /onOpenAgent/u);
  assert.match(onboarding, /onRetry/u);
});
