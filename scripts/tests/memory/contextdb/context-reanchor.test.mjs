import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtemp, mkdir, readFile, realpath, rm, writeFile } from 'node:fs/promises';
import { spawnSync } from 'node:child_process';
import os from 'node:os';
import path from 'node:path';
import { run as runHook } from '../../../lib/clients/continuity/hook.mjs';
import { ANCHOR_PREFIX, prepareAnchor, runContextCommand } from '../../../lib/clients/continuity/reanchor.mjs';
import { writeHandoffPacket } from '../../../lib/memory/contextdb/runtime/handoff.mjs';

function collector() {
  return {
    text: '',
    write(chunk) { this.text += String(chunk); },
  };
}

async function fixture() {
  const root = await mkdtemp(path.join(os.tmpdir(), 'aios-reanchor-'));
  const session = path.join(root, '.aios', 'context-db', 'sessions', 's1');
  await mkdir(session, { recursive: true });
  await mkdir(path.join(root, '.aios', 'context-db', 'transcripts'), { recursive: true });
  await writeFile(path.join(session, 'meta.json'), JSON.stringify({
    sessionId: 's1', agent: 'claude', project: 'demo', goal: 'ship', updatedAt: '2026-12-21T00:00:00.000Z',
  }));
  await writeFile(path.join(session, 'handoff.json'), JSON.stringify({
    fromSessionId: 's0', agentType: 'claude-code', role: 'implementer',
    intent: 'continue the build', progress: 'half done',
    nextActions: ['run tests'], blockers: [], schemaVersion: 3,
    baseRevision: 'b1', contextRevision: 'c1', packetRef: 'p1', receiptRef: 'r1',
    verificationRefs: ['tests'],
  }));
  await writeFile(path.join(session, 'l1-checkpoints.jsonl'), `${JSON.stringify({
    status: 'running', summary: 'checkpoint alpha', nextActions: ['finish task'],
  })}\n`);
  await writeFile(path.join(root, '.aios', 'context-db', 'transcripts', 'projection.jsonl'), `${JSON.stringify({
    eventId: 'e1', client: 'claude', sessionId: 's1', role: 'user', text: 'latest transcript turn',
  })}\n`);
  return root;
}

test('hook SessionStart compact re-anchors with fixed prefix and stays idempotent', async () => {
  const root = await fixture();
  try {
    const payload = JSON.stringify({
      hook_event_name: 'SessionStart', cwd: root, session_id: 's1', source: 'compact',
    });
    const first = await runHook('claude', payload);
    assert.match(first.hookSpecificOutput.additionalContext, new RegExp(`^${ANCHOR_PREFIX}`));
    assert.match(first.hookSpecificOutput.additionalContext, /### Handoff/);
    assert.match(first.hookSpecificOutput.additionalContext, /continue the build/);
    assert.match(first.hookSpecificOutput.additionalContext, /checkpoint alpha/);
    assert.match(first.hookSpecificOutput.additionalContext, /latest transcript turn/);
    assert.equal(first.hookSpecificOutput.hookEventName, 'SessionStart');
    const stateFile = path.join(root, '.aios', 'context-db', 'reload');
    const entries = await import('node:fs/promises').then((fs) => fs.readdir(stateFile));
    assert.equal(entries.length, 1);
    const before = await readFile(path.join(stateFile, entries[0]), 'utf8');
    const second = await runHook('claude', payload);
    const after = await readFile(path.join(stateFile, entries[0]), 'utf8');
    assert.equal(after, before, 'repeat hook delivery must not rewrite anchor state');
    assert.equal(second.hookSpecificOutput.additionalContext, first.hookSpecificOutput.additionalContext);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('hook UserPromptSubmit auto-claims lineage handoff once and third session gets no repeat', async () => {
  const root = await fixture();
  const previousCodemapInstall = process.env.AIOS_CODEMAP_AUTO_INSTALL;
  process.env.AIOS_CODEMAP_AUTO_INSTALL = '0';
  try {
    const cwd = await realpath(root);
    const written = await writeHandoffPacket(cwd, 's1', {
      fromSessionId: 'claude-source', agentType: 'claude-code', role: 'implementer',
      intent: 'finish v10.5 claim-once', progress: 'handoff ready',
      nextActions: ['run focused tests'], blockers: [],
      schemaVersion: 3,
      baseRevision: 'b1', contextRevision: 'c1', packetRef: 'p1', receiptRef: 'r1',
      verificationRefs: ['tests'],
    });
    assert.equal(written.receivingCwd, cwd);
    const first = await runHook('codex', JSON.stringify({
      hook_event_name: 'UserPromptSubmit', cwd, session_id: 'codex-receiver',
      prompt: 'continue the handoff work',
    }));
    assert.match(first.hookSpecificOutput.additionalContext, /finish v10\.5 claim-once/);
    const claimed = JSON.parse(await readFile(
      path.join(root, '.aios', 'context-db', 'sessions', 's1', 'handoff.json'), 'utf8'));
    assert.equal(claimed.claimStatus, 'claimed');
    assert.equal(claimed.claimedBy, 'codex-receiver');
    assert.equal(claimed.schemaVersion, 3);
    const third = await runHook('claude', JSON.stringify({
      hook_event_name: 'UserPromptSubmit', cwd, session_id: 'third-session',
      prompt: 'continue the handoff work',
    }));
    assert.doesNotMatch(third.hookSpecificOutput.additionalContext, /finish v10\.5 claim-once/);
  } finally {
    if (previousCodemapInstall == null) delete process.env.AIOS_CODEMAP_AUTO_INSTALL;
    else process.env.AIOS_CODEMAP_AUTO_INSTALL = previousCodemapInstall;
    await rm(root, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
  }
});

test('reanchor does not inject a handoff claimed by another session', async () => {
  const root = await fixture();
  try {
    const ownPath = path.join(root, '.aios', 'context-db', 'sessions', 's1', 'handoff.json');
    const own = JSON.parse(await readFile(ownPath, 'utf8'));
    await writeFile(ownPath, JSON.stringify({ ...own, claimStatus: 'superseded' }));
    const claimedDir = path.join(root, '.aios', 'context-db', 'sessions', 'claimed');
    await mkdir(claimedDir, { recursive: true });
    await writeFile(path.join(claimedDir, 'handoff.json'), JSON.stringify({
      fromSessionId: 'claimed', agentType: 'claude-code', role: 'implementer',
      intent: 'claimed elsewhere intent', progress: 'claimed elsewhere progress',
      nextActions: [], blockers: [], claimStatus: 'claimed', claimedBy: 'other-session',
    }));
    const result = await runHook('claude', JSON.stringify({
      hook_event_name: 'SessionStart', cwd: root, session_id: 'third', source: 'compact',
    }));
    assert.doesNotMatch(result.hookSpecificOutput.additionalContext, /claimed elsewhere/);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('reanchor does not inject another session transcript into a fresh session', async () => {
  const root = await fixture();
  try {
    const result = await runHook('claude', JSON.stringify({
      hook_event_name: 'SessionStart', cwd: root, session_id: 'fresh-session', source: 'compact',
    }));
    assert.doesNotMatch(result.hookSpecificOutput.additionalContext, /latest transcript turn/);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('reanchor skips superseded handoff packets and falls back to the latest active packet', async () => {
  const root = await fixture();
  try {
    const supersededDir = path.join(root, '.aios', 'context-db', 'sessions', 's2');
    await mkdir(supersededDir, { recursive: true });
    await writeFile(path.join(supersededDir, 'meta.json'), JSON.stringify({
      sessionId: 's2', agent: 'claude', project: 'demo', updatedAt: '2026-12-21T01:00:00.000Z',
    }));
    await writeFile(path.join(supersededDir, 'handoff.json'), JSON.stringify({
      fromSessionId: 's2', agentType: 'claude-code', role: 'implementer',
      intent: 'stale superseded packet', progress: 'obsolete work',
      nextActions: [], blockers: [], claimStatus: 'superseded',
    }));
    const payload = JSON.stringify({
      hook_event_name: 'SessionStart', cwd: root, session_id: 's2', source: 'compact',
    });
    const result = await runHook('claude', payload);
    assert.match(result.hookSpecificOutput.additionalContext, /### Handoff/);
    assert.match(result.hookSpecificOutput.additionalContext, /continue the build/);
    assert.doesNotMatch(result.hookSpecificOutput.additionalContext, /stale superseded packet/);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('explicit context reload is available and suppresses duplicate injection', async () => {
  const root = await fixture();
  try {
    const stdout = collector();
    const stderr = collector();
    const args = ['reload', '--session', 's2', '--client', 'codex', '--workspace', root];
    const first = await runContextCommand(args, { rootDir: root, projectRoot: root, stdout, stderr });
    assert.equal(first.exitCode, 0);
    assert.equal(stderr.text, '');
    const one = JSON.parse(stdout.text);
    assert.equal(one.ok, true);
    assert.equal(one.changed, true);
    assert.equal(one.injected, true);
    assert.equal(one.duplicate, false);
    assert.match(one.block, new RegExp(`^${ANCHOR_PREFIX}`));
    const before = await readFile(one.path, 'utf8');
    stdout.text = '';
    const second = await runContextCommand(args, { rootDir: root, projectRoot: root, stdout, stderr });
    assert.equal(second.exitCode, 0);
    const two = JSON.parse(stdout.text);
    assert.equal(two.anchorId, one.anchorId);
    assert.equal(two.changed, false);
    assert.equal(two.injected, false);
    assert.equal(two.duplicate, true);
    assert.equal(two.block, '');
    assert.equal(await readFile(one.path, 'utf8'), before);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('aios context reload resolves through the public CLI', async () => {
  const root = await fixture();
  try {
    const cli = path.resolve('scripts/aios.mjs');
    const result = spawnSync(process.execPath, [cli, 'context', 'reload', '--session', 's3', '--workspace', root], {
      cwd: root, encoding: 'utf8', windowsHide: true, timeout: 60000,
    });
    assert.equal(result.status, 0, result.stderr);
    const payload = JSON.parse(result.stdout);
    assert.equal(payload.ok, true);
    assert.match(payload.block, new RegExp(`^${ANCHOR_PREFIX}`));
    const again = spawnSync(process.execPath, [cli, 'context', 'reload', '--session', 's3', '--workspace', root], {
      cwd: root, encoding: 'utf8', windowsHide: true, timeout: 60000,
    });
    const second = JSON.parse(again.stdout);
    assert.equal(second.duplicate, true);
    assert.equal(second.anchorId, payload.anchorId);
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});

test('prepareAnchor refuses symlinked reload state', async () => {
  const root = await fixture();
  try {
    const outside = await mkdtemp(path.join(os.tmpdir(), 'aios-reanchor-out-'));
    await mkdir(path.join(root, '.aios', 'context-db', 'reload'), { recursive: true });
    const { symlink } = await import('node:fs/promises');
    await rm(path.join(root, '.aios', 'context-db', 'reload'), { recursive: true, force: true });
    await symlink(outside, path.join(root, '.aios', 'context-db', 'reload'), 'junction');
    await assert.rejects(() => prepareAnchor(root, { sessionId: 'x' }), /symlink/);
    await rm(outside, { recursive: true, force: true });
  } finally {
    await rm(root, { recursive: true, force: true });
  }
});
