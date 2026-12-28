import assert from 'node:assert/strict';
import { readFileSync, writeFileSync, existsSync, mkdtempSync, rmSync, mkdirSync } from 'node:fs';
import { stripTypeScriptTypes } from 'node:module';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

import { createClientInstallPreviewGate } from '../../../../../../apps/shell/ui/src/app/api/actions/client-install-preview.mjs';

const context = ['/fake/project', '/fake/scripts/aios.mjs'];
const argvFor = (client, dryRun) => [
  '/fake/scripts/aios.mjs', 'setup', ...(dryRun ? ['--dry-run'] : []),
  '--components', 'skills,native,agents', '--skip-doctor', '--client', client, ...(dryRun ? [] : ['--yes']),
];

test('client setup preview issues a fresh one-time approval bound to the client argv', () => {
  const gate = createClientInstallPreviewGate({ context });
  const preview = gate.issue({ id: 'client.setup.preview', argv: argvFor('codex', true), exitCode: 0 });
  assert.match(preview.id, /^[0-9a-f-]{36}$/u);
  assert.ok(preview.expiresAt > Date.now());

  const approved = gate.authorize({
    id: 'client.setup.apply', client: 'codex', confirm: true,
    previewId: preview.id, argv: argvFor('codex', false),
  });
  assert.equal(approved.ok, true);
  assert.equal(gate.authorize({
    id: 'client.setup.apply', client: 'codex', confirm: true,
    previewId: preview.id, argv: argvFor('codex', false),
  }).error, 'preview-required');
});

test('client setup apply rejects direct, stale, cross-client, and changed-argv requests', () => {
  let now = 1000;
  const gate = createClientInstallPreviewGate({ context, now: () => now, ttlMs: 10 });
  const direct = gate.authorize({ id: 'client.setup.apply', client: 'codex', confirm: true, argv: argvFor('codex', false) });
  assert.equal(direct.error, 'preview-required');

  const expired = gate.issue({ id: 'client.setup.preview', argv: argvFor('codex', true), exitCode: 0 });
  now = 1011;
  assert.equal(gate.authorize({
    id: 'client.setup.apply', client: 'codex', confirm: true, previewId: expired.id,
    argv: argvFor('codex', false),
  }).error, 'preview-required');

  const crossClient = gate.issue({ id: 'client.setup.preview', argv: argvFor('codex', true), exitCode: 0 });
  assert.equal(gate.authorize({
    id: 'client.setup.apply', client: 'claude', confirm: true, previewId: crossClient.id,
    argv: argvFor('claude', false),
  }).error, 'preview-required');

  const changed = gate.issue({ id: 'client.setup.preview', argv: argvFor('codex', true), exitCode: 0 });
  assert.equal(gate.authorize({
    id: 'client.setup.apply', client: 'codex', confirm: true, previewId: changed.id,
    argv: [...argvFor('codex', false), '--force'],
  }).error, 'preview-required');
});

test('client setup preview never issues approval for a failed command', () => {
  const gate = createClientInstallPreviewGate({ context });
  assert.equal(gate.issue({ id: 'client.setup.preview', argv: argvFor('codex', true), exitCode: 1 }), null);
});

test('actions route returns a preview id and refuses cross-client or direct apply', async (t) => {
  const routeUrl = new URL('../../../../../../apps/shell/ui/src/app/api/actions/[id]/route.ts', import.meta.url);
  const executable = stripTypeScriptTypes(readFileSync(routeUrl, 'utf8'), { sourceUrl: routeUrl.href })
    .replace(/from '(\.[^']+)'/gu, (_match, specifier) => `from '${new URL(specifier, routeUrl).href}'`);
  const { POST } = await import(`data:text/javascript;base64,${Buffer.from(executable).toString('base64')}`);
  const root = mkdtempSync(path.join(os.tmpdir(), 'aios-client-preview-route-'));
  const previousRoot = process.env.AIOS_PROJECT_ROOT;
  t.after(() => {
    if (previousRoot === undefined) delete process.env.AIOS_PROJECT_ROOT;
    else process.env.AIOS_PROJECT_ROOT = previousRoot;
    rmSync(root, { recursive: true, force: true });
  });
  process.env.AIOS_PROJECT_ROOT = root;
  mkdirSync(path.join(root, 'scripts'));
  mkdirSync(path.join(root, 'config'));
  writeFileSync(path.join(root, 'config', 'host-capabilities.json'), JSON.stringify({ clients: { codex: {}, claude: {} } }));
  writeFileSync(path.join(root, 'scripts', 'aios.mjs'), `
import { appendFileSync } from 'node:fs';
appendFileSync(process.env.AIOS_PROJECT_ROOT + '/calls.jsonl', JSON.stringify(process.argv.slice(2)) + '\\n');
console.log('setup preview');
`);
  const post = async (id, body) => {
    const response = await POST(new Request(`http://localhost/api/actions/${id}`, {
      method: 'POST', headers: { 'content-type': 'application/json' }, body: JSON.stringify(body),
    }), { params: Promise.resolve({ id }) });
    return { status: response.status, text: await response.text() };
  };
  const resultFrame = (text) => {
    const frame = text.split('\n\n').find((part) => part.startsWith('event: result\n'));
    return frame ? JSON.parse(frame.split('data: ')[1]) : null;
  };

  const previewResponse = await post('client.setup.preview', { client: 'codex' });
  assert.equal(previewResponse.status, 200);
  const preview = resultFrame(previewResponse.text).preview;
  assert.match(preview.id, /^[0-9a-f-]{36}$/u);

  const crossClient = await post('client.setup.apply', { client: 'claude', confirm: true, previewId: preview.id });
  assert.equal(crossClient.status, 409);
  assert.match(crossClient.text, /preview-required/u);

  const direct = await post('client.setup.apply', { client: 'codex', confirm: true });
  assert.equal(direct.status, 409);
  assert.match(direct.text, /preview-required/u);

  const fresh = resultFrame((await post('client.setup.preview', { client: 'codex' })).text).preview;
  const applied = await post('client.setup.apply', { client: 'codex', confirm: true, previewId: fresh.id });
  assert.equal(applied.status, 200);
  assert.equal(resultFrame(applied.text).ok, true);

  const runtimePreviewResponse = await post('runtime.setup.preview', {});
  assert.equal(runtimePreviewResponse.status, 200);
  const runtimePreview = resultFrame(runtimePreviewResponse.text).preview;
  assert.match(runtimePreview.id, /^[0-9a-f-]{36}$/u);
  const runtimeDirect = await post('runtime.setup.apply', { confirm: true });
  assert.equal(runtimeDirect.status, 409);
  assert.match(runtimeDirect.text, /preview-required/u);
  const runtimeApplied = await post('runtime.setup.apply', { confirm: true, previewId: runtimePreview.id });
  assert.equal(runtimeApplied.status, 200);
  assert.equal(resultFrame(runtimeApplied.text).ok, true);
  assert.equal(existsSync(path.join(root, 'calls.jsonl')), true);
  const calls = readFileSync(path.join(root, 'calls.jsonl'), 'utf8').trim().split('\n').map((line) => JSON.parse(line));
  assert.equal(calls.length, 5);
  assert.deepEqual(calls[3], ['setup', '--dry-run', '--components', 'shell', '--skip-doctor']);
  assert.deepEqual(calls[4], ['setup', '--components', 'shell', '--skip-doctor', '--yes']);
});
