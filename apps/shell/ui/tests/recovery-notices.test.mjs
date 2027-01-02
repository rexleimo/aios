import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import test from 'node:test';

const here = path.dirname(fileURLToPath(import.meta.url));
const sourceRoot = path.resolve(here, '../src/components/console');

function read(relativePath) {
  return fs.readFileSync(path.join(sourceRoot, relativePath), 'utf8');
}

test('routing and memory failures use recovery notices with expandable diagnostics', () => {
  const shared = read('recovery-notice.tsx');
  assert.match(shared, /<details\b/u);
  assert.match(shared, /查看技术详情/u);
  assert.match(shared, /details\?: string \| null/u);

  const operationalSurfaces = [
    'gateway-workspace.tsx',
    'gateway/request-history.tsx',
    'memory-workspace.tsx',
    'flows/memory-detail.tsx',
    'model-routing/agent-access-panel.tsx',
    'model-routing/agent-overview.tsx',
    'model-routing/gateway-control.tsx',
    'model-routing/routing-graph.tsx',
  ];
  for (const relativePath of operationalSurfaces) {
    const source = read(relativePath);
    assert.match(source, /RecoveryNotice/u, `${relativePath} should render a recovery notice`);
    assert.match(source, /recovery\./u, `${relativePath} should use a translated recovery message`);
  }
});

test('known model-routing raw error leaks stay out of user-facing feedback', () => {
  const checks = [
    ['gateway/routing-profiles.tsx', /error instanceof Error \? error\.message/u],
    ['gateway/routing-profiles.tsx', /方案未应用：\{value0\}/u],
    ['gateway/model-source-provider-dialog.tsx', /validationError\.message/u],
  ];
  for (const [relativePath, pattern] of checks) {
    assert.doesNotMatch(read(relativePath), pattern, `${relativePath} still exposes a raw error`);
  }
});
