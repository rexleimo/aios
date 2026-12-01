import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { binary, cleanup, root } from './mcp-client.mjs';

const timeFields = new Set(['ts', 'createdAt', 'updatedAt', 'generatedAt', 'lastEventAt', 'lastCheckpointAt', 'syncedAt', 'recordedAt']);

function normalized(value, workspace) {
  if (Array.isArray(value)) return value.map(item => normalized(item, workspace));
  if (value && typeof value === 'object') {
    const result = {};
    for (const [key, item] of Object.entries(value)) {
      if (timeFields.has(key) && typeof item === 'string') {
        assert.ok(Number.isFinite(Date.parse(item)), `${key} must contain a valid time: ${item}`);
        result[key] = '<time>';
      } else if (key === 'tsEpoch') {
        assert.equal(item, Date.parse(value.ts), 'epoch must agree with its actual timestamp');
        result[key] = '<epoch>';
      } else if (key === 'tookMs') {
        assert.ok(Number.isFinite(item) && item >= 0, 'elapsed time must be measured');
        result[key] = '<elapsed>';
      } else result[key] = normalized(item, workspace);
    }
    return result;
  }
  return typeof value === 'string' ? value.replaceAll(workspace, '<workspace>') : value;
}

const scrub = (value, workspace) => value.replaceAll(workspace, '<workspace>')
  .replace(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z/gu, '<time>');

async function fixture(t, legacy = false) {
  const base = await mkdtemp(path.join(os.tmpdir(), 'aios-native-contextdb-'));
  cleanup(t, () => rm(base, { recursive: true, force: true }));
  const native = path.join(base, 'native project');
  await mkdir(native, { recursive: true });
  if (legacy) await mkdir(path.join(native, 'memory/context-db'), { recursive: true });
  const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1', CONTEXTDB_SEMANTIC: '1' };
  for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
  env.PATH = path.join(base, 'no-node-on-path');
  function run(args, raw = false) {
    const result = spawnSync(binary, ['contextdb', ...args, '--workspace', native],
      { cwd: root, env, encoding: 'utf8', windowsHide: true, timeout: 20000 });
    assert.equal(result.error, undefined, result.error?.message);
    return { status: result.status, stdout: raw || result.status !== 0 ? result.stdout : JSON.parse(result.stdout), stderr: result.stderr };
  }
  return {
    base, native, env,
    ok(args, raw = false) {
      const actual = run(args, raw);
      assert.equal(actual.status, 0, `${args.join(' ')}: ${actual.stderr}`);
      assert.equal(actual.stderr, '', `${args.join(' ')} stderr`);
      return raw ? scrub(actual.stdout, native) : normalized(actual.stdout, native);
    },
    failure(args, expectedStderr) {
      const actual = run(args, true);
      assert.equal(actual.status, 1, `${args.join(' ')} status`);
      assert.equal(actual.stdout, '', `${args.join(' ')} stdout`);
      if (expectedStderr instanceof RegExp) assert.match(actual.stderr, expectedStderr);
      else assert.equal(actual.stderr, expectedStderr);
    },
  };
}

const deploymentExplain = { matchedTokens: ['deployment'], queryTokens: ['deployment'], retrievalMode: 'semantic',
  scoreParts: { recency: 0, semantic: 1, textMatch: 1 }, suppressionReasons: [] };
const telemetry = { cost: { usd: 0.2 }, elapsedMs: 12, retryCount: 2, verification: { evidence: 'local test', result: 'passed' } };
const userTurn = { outcome: 'success', turnId: 'turn-1', turnType: 'main' };

function expectedPack(windowLine) {
  return `# ContextDB Report\n\n- Generated: <time>\n- Session: fixture\n- Agent: fixture\n- Project: fixture\n`
    + `- Goal: deployment continuity\n- Status: done\n- Event Filters: kinds=(all) refs=(all)\n${windowLine}\n\n`
    + `## Session Summary\n# Session fixture\n\n- Agent: fixture\n- Project: fixture\n- Goal: deployment continuity\n`
    + `- Status: done\n- Updated: <time>\n\n## Summary\ndeployment checked ✅\n\n## Next Actions\n- inspect\n- ship\n\n`
    + `## Telemetry\n- Verification: passed (local test)\n- Retry Count: 2\n- Elapsed: 12 ms\n- Cost: usd=0.2\n\n`
    + `## Artifacts\n- README.md\n- src/a.ts\n\n## Continuity\n- Intent: deployment continuity\n- Updated: <time>\n\n`
    + `deployment checked ✅\n\nTouched Files:\n- README.md\n- src/a.ts\n\nNext Actions:\n- inspect\n- ship\n\n`
    + `## Latest Checkpoint\n- Status: done\n- Time: <time>\n- Sequence: 1\n\nNext Actions:\n- inspect\n- ship\n\n`
    + `Telemetry:\n- Verification: passed (local test)\n- Retry Count: 2\n- Elapsed: 12 ms\n- Cost: usd=0.2\n\n`
    + `Artifacts:\n- README.md\n- src/a.ts\n\n## Related Checkpoints\n1. (none)\n\n## Event Log\n`
    + `1. [<time>] (fixture#1) user/message refs=[README.md, src/a.ts] turn=[turn=turn-1 type=main]: deployment 文章发布 evidence\n`
    + `2. [<time>] (fixture#2) assistant/result: deployment completed\n\n## Offload References\n1. (none)\n`;
}

function expectedGraph(relative, includeEvents) {
  const ref = (id, label, sourcePath) => ({ id, label, metadata: { exists: false }, refs: [sourcePath], risk: 'none', sourcePath, summary: sourcePath, trust: 0.7, type: 'ref' });
  const baseNodes = [
    { id: 'project:fixture', label: 'fixture', project: 'fixture', refs: [], risk: 'none', sourcePath: relative, summary: 'ContextDB memory genealogy for fixture', trust: 1, type: 'project' },
    { agent: 'fixture', id: 'session:fixture', label: 'fixture · deployment continuity', metadata: { tags: ['Go', '中文'] }, project: 'fixture', refs: [], risk: 'none', sessionId: 'fixture', sourcePath: `${relative}/sessions/fixture/meta.json`, status: 'done', summary: 'deployment continuity', trust: 0.9, ts: '<time>', type: 'session' },
    { agent: 'fixture', id: 'checkpoint:fixture#C1', label: 'C1 · done', metadata: { nextActions: ['inspect', 'ship'], telemetry }, project: 'fixture', refs: ['README.md', 'src/a.ts', 'inspect', 'ship'], risk: 'none', sessionId: 'fixture', sourcePath: `${relative}/sessions/fixture/l1-checkpoints.jsonl`, status: 'done', summary: 'deployment checked ✅', trust: 0.95, ts: '<time>', type: 'checkpoint' },
    ref('ref:readme.md:b335630551', 'README.md', 'README.md'),
    ref('ref:a.ts:072fc23b94', 'a.ts', 'src/a.ts'),
    ref('ref:inspect:14a6063775', 'inspect', 'inspect'),
    ref('ref:ship:e5d5b97113', 'ship', 'ship'),
  ];
  const eventNodes = [
    { agent: 'fixture', hiddenRaw: true, id: 'event:fixture#1', label: 'user/message #1', metadata: { kind: 'message', role: 'user', turn: userTurn }, project: 'fixture', refs: ['README.md', 'src/a.ts'], risk: 'none', sessionId: 'fixture', sourcePath: `${relative}/sessions/fixture/l2-events.jsonl`, summary: 'deployment 文章发布 evidence', trust: 0.6, ts: '<time>', type: 'event' },
    { agent: 'fixture', hiddenRaw: true, id: 'event:fixture#2', label: 'assistant/result #2', metadata: { kind: 'result', role: 'assistant', turn: null }, project: 'fixture', refs: [], risk: 'missing-evidence', sessionId: 'fixture', sourcePath: `${relative}/sessions/fixture/l2-events.jsonl`, summary: 'deployment completed', trust: 0.6, ts: '<time>', type: 'event' },
  ];
  const continuityNode = { agent: 'fixture', id: 'continuity:fixture', label: 'Continuity summary',
    metadata: { intent: 'deployment continuity', nextActions: ['inspect', 'ship'], schemaVersion: 1, sessionId: 'fixture', summary: 'deployment checked ✅', touchedFiles: ['README.md', 'src/a.ts'], updatedAt: '<time>' },
    project: 'fixture', refs: ['README.md', 'src/a.ts', 'inspect', 'ship'], risk: 'none', sessionId: 'fixture', sourcePath: `${relative}/sessions/fixture/continuity.json`, summary: 'deployment checked ✅', trust: 0.78, ts: '<time>', type: 'continuity' };
  const refEdges = (source, targets) => targets.map(target => ({ label: 'ref', source, strength: 0.72, target, type: 'references' }));
  const allRefs = ['ref:readme.md:b335630551', 'ref:a.ts:072fc23b94', 'ref:inspect:14a6063775', 'ref:ship:e5d5b97113'];
  const edges = [
    { label: 'session', source: 'project:fixture', strength: 1, target: 'session:fixture', type: 'contains' },
    { label: 'checkpoint', source: 'session:fixture', strength: 0.92, target: 'checkpoint:fixture#C1', type: 'contains' },
    { label: 'latest-state', source: 'checkpoint:fixture#C1', strength: 0.62, target: 'session:fixture', type: 'summarizes' },
    ...refEdges('checkpoint:fixture#C1', allRefs),
    ...(includeEvents ? [
      { label: 'event', source: 'session:fixture', strength: 0.55, target: 'event:fixture#1', type: 'contains' },
      { label: 'event-window', source: 'checkpoint:fixture#C1', strength: 0.45, target: 'event:fixture#1', type: 'summarizes' },
      ...refEdges('event:fixture#1', allRefs.slice(0, 2)),
      { label: 'event', source: 'session:fixture', strength: 0.55, target: 'event:fixture#2', type: 'contains' },
      { label: 'event-window', source: 'checkpoint:fixture#C1', strength: 0.45, target: 'event:fixture#2', type: 'summarizes' },
    ] : []),
    { label: 'continuity', source: 'session:fixture', strength: 0.78, target: 'continuity:fixture', type: 'contains' },
    { label: 'continuity', source: 'continuity:fixture', strength: 0.68, target: 'session:fixture', type: 'inherits' },
    ...refEdges('continuity:fixture', allRefs),
  ];
  return {
    edges, generatedAt: '<time>', limits: { eventsPerSession: 20, includeEvents, requestedLimit: 40 },
    nodes: [...baseNodes, ...(includeEvents ? eventNodes : []), continuityNode],
    project: 'fixture', root: 'project:fixture', schemaVersion: 1,
    summary: includeEvents
      ? { checkpoints: 1, edges: 19, events: 2, hiddenEvents: 0, nodes: 10, refs: 4, risks: { blocked: 0, failed: 0, 'missing-evidence': 1, none: 9, stale: 0 }, sessions: 1 }
      : { checkpoints: 1, edges: 13, events: 0, hiddenEvents: 2, nodes: 8, refs: 4, risks: { blocked: 0, failed: 0, 'missing-evidence': 0, none: 8, stale: 0 }, sessions: 1 },
    warnings: [],
  };
}

for (const legacy of [false, true]) {
  test(`native ContextDB CLI retains ${legacy ? 'legacy' : 'current'} data and every one-shot verb`, async t => {
    const f = await fixture(t, legacy);
    const relative = legacy ? 'memory/context-db' : '.aios/context-db';
    const dbRoot = path.join('<workspace>', relative);
    const dbPath = path.join(dbRoot, 'index', 'context.db');
    const sessionMeta = { agent: 'fixture', createdAt: '<time>', goal: 'deployment continuity', project: 'fixture',
      schemaVersion: 1, sessionId: 'fixture', status: 'running', tags: ['Go', '中文'], updatedAt: '<time>' };
    const ev1 = { kind: 'message', refs: ['README.md', 'src/a.ts'], role: 'user', seq: 1, text: 'deployment 文章发布 evidence', ts: '<time>', turn: userTurn };
    const ev2 = { kind: 'result', refs: [], role: 'assistant', seq: 2, text: 'deployment completed', ts: '<time>' };
    const cp1 = { artifacts: ['README.md', 'src/a.ts'], nextActions: ['inspect', 'ship'], seq: 1, status: 'done', summary: 'deployment checked ✅', telemetry, ts: '<time>' };

    assert.deepEqual(f.ok(['init']), { dbRoot, ok: true, workspaceRoot: '<workspace>' });
    assert.deepEqual(f.ok(['session:new', '--agent', 'fixture', '--project', 'fixture', '--goal', 'deployment continuity', '--session-id', 'fixture', '--tags', 'Go,中文']), sessionMeta);
    assert.deepEqual(f.ok(['session:latest', '--agent', 'fixture', '--project', 'fixture']), { session: sessionMeta });
    const eventArgs = ['event:add', '--session', 'fixture', '--role', 'user', '--text', 'deployment 文章发布 evidence', '--refs', 'README.md, src/a.ts,README.md', '--turn-id', 'turn-1', '--turn-type', 'main', '--outcome', 'success'];
    assert.deepEqual(f.ok(eventArgs), ev1);
    assert.deepEqual(f.ok(eventArgs), ev1); // actual public dedup: sequence remains one
    assert.deepEqual(f.ok(['event:add', '--session', 'fixture', '--role', 'assistant', '--text', 'deployment completed', '--kind', 'result']), ev2);
    assert.deepEqual(f.ok(['checkpoint', '--session', 'fixture', '--summary', 'deployment checked ✅', '--status', 'done', '--next', 'inspect|ship', '--artifacts', 'README.md|src/a.ts', '--verify-result', 'passed', '--verify-evidence', 'local test', '--retry-count', '2', '--elapsed-ms', '12.5', '--cost-usd', '0.2']), cp1);
    assert.deepEqual(f.ok(['event:get', '--id', 'fixture#1']), { agent: 'fixture', event: ev1, eventId: 'fixture#1', project: 'fixture', sessionId: 'fixture' });

    const hitEv2 = { agent: 'fixture', eventId: 'fixture#2', explain: deploymentExplain, kind: 'result', project: 'fixture', refs: [], role: 'assistant', seq: 2, sessionId: 'fixture', signatureHash: '33cdd3b19283b10e', text: 'deployment completed', textHash: 'f286057b329ac158', ts: '<time>', tsEpoch: '<epoch>' };
    const hitEv1 = { agent: 'fixture', eventId: 'fixture#1', explain: deploymentExplain, kind: 'message', project: 'fixture', refs: ['README.md', 'src/a.ts'], role: 'user', seq: 1, sessionId: 'fixture', signatureHash: '0ea57b4ba3b1f4a9', text: 'deployment 文章发布 evidence', textHash: '1c01ca030330fa03', ts: '<time>', tsEpoch: '<epoch>' };
    const hitCp1 = { agent: 'fixture', artifacts: ['README.md', 'src/a.ts'], checkpointId: 'fixture#C1', explain: deploymentExplain, nextActions: ['inspect', 'ship'], project: 'fixture', seq: 1, sessionId: 'fixture', status: 'done', summary: 'deployment checked ✅', telemetry, ts: '<time>', tsEpoch: '<epoch>' };
    assert.deepEqual(f.ok(['search', '--query', 'deployment', '--scope', 'events', '--semantic', '--explain', '--limit', '3']), { results: [hitEv2, hitEv1] });
    assert.deepEqual(f.ok(['search', '--query', 'deployment', '--scope', 'checkpoints', '--semantic', '--explain', '--limit', '3']), { results: [hitCp1] });
    assert.deepEqual(f.ok(['search', '--query', 'deployment', '--scope', 'all', '--semantic', '--explain', '--limit', '3']), {
      results: [{ ...hitCp1, itemType: 'checkpoint' }, { ...hitEv2, itemType: 'event' }, { ...hitEv1, itemType: 'event' }],
    });
    const { explain: _unused, ...hitEv1Plain } = hitEv1;
    assert.deepEqual(f.ok(['search', '--query', 'deployment', '--refs', 'README.md', '--role', 'user']), { results: [hitEv1Plain] });

    assert.deepEqual(f.ok(['recall:sessions', '--query', 'deployment', '--explain-score']), {
      results: [{
        agent: 'fixture', createdAt: '<time>', goal: 'deployment continuity',
        highlights: [
          { id: 'fixture#C1', itemType: 'checkpoint', label: 'checkpoint/done', refs: ['README.md', 'src/a.ts'], score: 1, text: 'deployment checked ✅', ts: '<time>' },
          { id: 'fixture#2', itemType: 'event', label: 'assistant/result', refs: [], score: 1, text: 'deployment completed', ts: '<time>' },
          { id: 'fixture#1', itemType: 'event', label: 'user/message', refs: ['README.md', 'src/a.ts'], score: 0.5, text: 'deployment 文章发布 evidence', ts: '<time>' },
        ],
        matchScore: 2.7012, project: 'fixture',
        scoreExplanation: {
          formula: 'total=(lexical + goalMatch*0.35 + recencyDecay*0.25) * (1 + projectMatch*0.35)',
          goalMatch: 0.7, lexical: 2.2062, lexicalCheckpointRank: 0.65, lexicalCheckpointText: 0.2567,
          lexicalEventRank: 0.825, lexicalEventText: 0.4745, matchedCheckpoints: 1, matchedEvents: 2,
          projectMatch: 0, projectWeight: 1, recencyAgeHours: 0, recencyDecay: 1,
        },
        sessionId: 'fixture', status: 'done', summary: 'Matched checkpoint: deployment checked ✅', updatedAt: '<time>',
      }],
    });
    assert.deepEqual(f.ok(['timeline', '--session', 'fixture']), {
      items: [
        { agent: 'fixture', details: 'deployment checked ✅', id: 'fixture#C1', itemType: 'checkpoint', label: 'checkpoint/done', project: 'fixture', refs: ['README.md', 'src/a.ts'], sessionId: 'fixture', ts: '<time>', tsEpoch: '<epoch>' },
        { agent: 'fixture', details: 'deployment completed', id: 'fixture#2', itemType: 'event', label: 'assistant/result', project: 'fixture', refs: [], sessionId: 'fixture', ts: '<time>', tsEpoch: '<epoch>' },
        { agent: 'fixture', details: 'deployment 文章发布 evidence', id: 'fixture#1', itemType: 'event', label: 'user/message', project: 'fixture', refs: ['README.md', 'src/a.ts'], sessionId: 'fixture', ts: '<time>', tsEpoch: '<epoch>' },
      ],
    });
    assert.deepEqual(f.ok(['genealogy', '--project', 'fixture', '--include-events', '--json']), expectedGraph(relative, true));
    assert.equal(f.ok(['context:pack', '--session', 'fixture', '--token-strategy', 'balanced', '--token-budget', '900', '--stdout'], true),
      expectedPack('- Event Window: selected=2 filtered=2 cap=30 tokenBudget=900 tokenUsed=20 strategy=balanced rawTokenUsed=20 compressed=0 dropped=0 truncated=0'));
    assert.equal(f.ok(['context:pack', '--session', 'fixture', '--recall', 'tail', '--no-dedupe', '--stdout'], true),
      expectedPack('- Event Window: selected=2 filtered=2 cap=30 tokenBudget=unbounded tokenUsed=20'));
    assert.deepEqual(f.ok(['hygiene:status']), { checkpoints: 1, dbRoot, events: 2, exports: 1, noiseReasons: {}, ok: true, sessions: 1, staleExports: 0, suspectedNoise: 0, workspaceRoot: '<workspace>' });
    assert.deepEqual(f.ok(['hygiene:prune-noise', '--dry-run']), { candidateReasons: {}, candidates: 0, dryRun: true, ok: true, removed: 0 });
    assert.deepEqual(f.ok(['hygiene:compact', '--dry-run']), { dryRun: true, ok: true, plannedActions: [], wouldRemoveNoise: 0, wouldRemoveStaleExports: 0 });
    assert.deepEqual(f.ok(['index:sync', '--force', '--stats']), {
      dbPath, forced: true, mode: 'incremental', ok: true, scannedCheckpoints: 0, scannedEvents: 0, scannedSessions: 1,
      skippedByThrottle: false, syncedAt: '<time>', tookMs: '<elapsed>', upsertedCheckpoints: 0, upsertedEvents: 0, upsertedSessions: 1, workspaceRoot: '<workspace>',
    });
    assert.deepEqual(f.ok(['index:rebuild']), { checkpoints: 1, dbPath, events: 2, ok: true, sessions: 1, tookMs: '<elapsed>', workspaceRoot: '<workspace>' });
    const guiHtml = path.join(root, 'scripts/lib/memory/genealogy-gui/index.html');
    assert.deepEqual(f.ok(['genealogy:serve', '--smoke', '--project', 'fixture', '--assets-root', root]), {
      assetsRoot: root, graph: expectedGraph(relative, false), guiHtml,
      htmlBytes: (await readFile(guiHtml)).length, ok: true, project: 'fixture', workspaceRoot: '<workspace>',
    });
    f.failure(['event:add', '--session', 'fixture'], 'Missing required option --role\n');
    f.failure(['hygiene:compact'], 'contextdb hygiene:compact currently supports --dry-run only\n');
    f.failure(['unsupported-command'], /^Unknown command: unsupported-command\n\nFilesystem Context DB CLI\n\nUsage:\n/u);

    const storeDir = path.join(f.native, relative, 'sessions/fixture');
    const readStore = async name => normalized(JSON.parse(await readFile(path.join(storeDir, name), 'utf8')), f.native);
    assert.deepEqual(await readStore('meta.json'), { ...sessionMeta, status: 'done' });
    assert.deepEqual(await readStore('state.json'), {
      lastCheckpointAt: '<time>', lastCheckpointSeq: 1, lastEventAt: '<time>', lastEventSeq: 2,
      nextActions: ['inspect', 'ship'], sessionId: 'fixture', status: 'done',
    });
    assert.deepEqual(await readStore('continuity.json'), {
      intent: 'deployment continuity', nextActions: ['inspect', 'ship'], schemaVersion: 1, sessionId: 'fixture',
      summary: 'deployment checked ✅', touchedFiles: ['README.md', 'src/a.ts'], updatedAt: '<time>',
    });
  });
}

test('native ContextDB preserves Unicode17 search explanations and hygiene classification', async t => {
  const f = await fixture(t);
  const dbRoot = path.join('<workspace>', '.aios/context-db');
  const query = 'compatneedle \ua7cb\u1c89\ua7cc\ua7da \u{16ea0}\u{16ea1} \u{2ebf0}\u{2ebf1}';
  const foldedTokens = ['compatneedle', '\u0264\u1c8a\ua7cd\ua7db', '\u{16ebb}\u{16ebc}', '\u{2ebf0}\u{2ebf1}'];
  assert.deepEqual(f.ok(['init']), { dbRoot, ok: true, workspaceRoot: '<workspace>' });
  assert.deepEqual(f.ok(['session:new', '--agent', 'fixture', '--project', 'fixture', '--goal', 'Unicode compatibility', '--session-id', 'unicode17']), {
    agent: 'fixture', createdAt: '<time>', goal: 'Unicode compatibility', project: 'fixture',
    schemaVersion: 1, sessionId: 'unicode17', status: 'running', tags: [], updatedAt: '<time>',
  });
  assert.deepEqual(f.ok(['event:add', '--session', 'unicode17', '--role', 'user', '--text', query]), {
    kind: 'message', refs: [], role: 'user', seq: 1, text: query, ts: '<time>',
  });
  assert.deepEqual(f.ok(['event:add', '--session', 'unicode17', '--role', 'assistant', '--text', '\u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1}']), {
    kind: 'message', refs: [], role: 'assistant', seq: 2, text: '\u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1}', ts: '<time>',
  });
  assert.deepEqual(f.ok(['search', '--query', query, '--semantic', '--explain']), {
    results: [{
      agent: 'fixture', eventId: 'unicode17#1',
      explain: { matchedTokens: foldedTokens, queryTokens: foldedTokens, retrievalMode: 'semantic',
        scoreParts: { recency: 0, semantic: 1, textMatch: 1 }, suppressionReasons: [] },
      kind: 'message', project: 'fixture', refs: [], role: 'user', seq: 1, sessionId: 'unicode17',
      signatureHash: '0c9b76dc0529e3ea', text: query, textHash: 'f505fe0e29339b3c', ts: '<time>', tsEpoch: '<epoch>',
    }],
  });
  assert.deepEqual(f.ok(['recall:sessions', '--query', query, '--explain-score']), {
    results: [{
      agent: 'fixture', createdAt: '<time>', goal: 'Unicode compatibility',
      highlights: [{ id: 'unicode17#1', itemType: 'event', label: 'user/message', refs: [], score: 1, text: query, ts: '<time>' }],
      matchScore: 1.196, project: 'fixture',
      scoreExplanation: {
        formula: 'total=(lexical + goalMatch*0.35 + recencyDecay*0.25) * (1 + projectMatch*0.35)',
        goalMatch: 0, lexical: 0.946, lexicalCheckpointRank: 0, lexicalCheckpointText: 0,
        lexicalEventRank: 0.55, lexicalEventText: 0.396, matchedCheckpoints: 0, matchedEvents: 1,
        projectMatch: 0, projectWeight: 1, recencyAgeHours: 0, recencyDecay: 1,
      },
      sessionId: 'unicode17', status: 'running', summary: `Matched event: ${query}`, updatedAt: '<time>',
    }],
  });
  assert.deepEqual(f.ok(['hygiene:status']), {
    checkpoints: 0, dbRoot, events: 2, exports: 0, noiseReasons: { low_signal_repetition: 1 },
    ok: true, sessions: 1, staleExports: 0, suspectedNoise: 1, workspaceRoot: '<workspace>',
  });
});

test('native ContextDB genealogy serves over real HTTP and stops its owned listener', async t => {
  const f = await fixture(t);
  const child = spawn(binary, ['contextdb', 'genealogy:serve', '--workspace', f.native, '--assets-root', root, '--project', 'fixture', '--port', '0', '--no-open'], {
    cwd: root, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true, env: f.env,
  });
  const closed = new Promise(resolve => child.once('close', resolve));
  cleanup(t, async () => {
    if (child.exitCode === null) child.kill('SIGTERM');
    let timer;
    try {
      await Promise.race([closed, new Promise((_, reject) => { timer = setTimeout(() => reject(new Error('Native genealogy listener did not stop')), 5000); })]);
    } finally { clearTimeout(timer); }
  });
  let stderr = '';
  child.stderr.setEncoding('utf8');
  child.stderr.on('data', chunk => { stderr = (stderr + chunk).slice(-4096); });
  const address = await new Promise((resolve, reject) => {
    let buffer = '';
    const timer = setTimeout(() => reject(new Error(`Native HTTP startup timed out: ${stderr}`)), 10000);
    child.stdout.setEncoding('utf8');
    child.stdout.on('data', chunk => {
      buffer += chunk;
      const match = buffer.match(/Memory Galaxy GUI -> (http:\/\/localhost:\d+)/u);
      if (match) { clearTimeout(timer); resolve(match[1]); }
    });
    child.once('error', error => { clearTimeout(timer); reject(error); });
    child.once('close', () => { clearTimeout(timer); reject(new Error(`Native HTTP stopped before startup: ${stderr}`)); });
  });
  const response = await fetch(address, { signal: AbortSignal.timeout(5000) });
  assert.equal(response.status, 200);
  assert.match(await response.text(), /__MEMORY_GALAXY_CONFIG__/u);
  const denied = await fetch(`${address}/api/sessions`, { headers: { Origin: 'https://foreign.example' }, signal: AbortSignal.timeout(5000) });
  assert.equal(denied.status, 403);
  assert.equal(await denied.text(), 'Forbidden origin');
  const duplicate = await new Promise((resolve, reject) => {
    const target = new URL('/api/sessions', address);
    const request = http.request(target, {
      headers: ['Host', target.host, 'Origin', address, 'Origin', 'https://foreign.example'], timeout: 5000,
    }, res => {
      let body = '';
      res.setEncoding('utf8');
      res.on('data', chunk => { body += chunk; });
      res.once('end', () => resolve({ status: res.statusCode, body, allowOrigin: res.headers['access-control-allow-origin'] }));
    });
    request.once('error', reject);
    request.once('timeout', () => request.destroy(new Error('Duplicate Origin request timed out')));
    request.end();
  });
  assert.deepEqual(duplicate, { status: 403, body: 'Forbidden origin', allowOrigin: undefined });
});
