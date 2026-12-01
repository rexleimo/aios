import assert from 'node:assert/strict';
import { spawn, spawnSync } from 'node:child_process';
import { mkdir, mkdtemp, readFile, rm } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import http from 'node:http';
import { binary, cleanup, root } from './mcp-client.mjs';

const oracle = [path.join(root, 'mcp-server/node_modules/tsx/dist/cli.mjs'), path.join(root, 'mcp-server/src/contextdb/shell/cli.ts')];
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

async function fixture(t, legacy = false) {
  const base = await mkdtemp(path.join(os.tmpdir(), 'aios-native-contextdb-'));
  cleanup(t, () => rm(base, { recursive: true, force: true }));
  const native = path.join(base, 'native project');
  const existing = path.join(base, 'oracle project');
  for (const workspace of [native, existing]) {
    await mkdir(workspace, { recursive: true });
    if (legacy) await mkdir(path.join(workspace, 'memory/context-db'), { recursive: true });
  }
  function run(workspace, isNative, args, raw = false) {
    const env = { ...process.env, AIOS_HOME: base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1', CONTEXTDB_SEMANTIC: '1', NODE_NO_WARNINGS: '1' };
    if (isNative) {
      for (const key of Object.keys(env)) if (key.toUpperCase() === 'PATH') delete env[key];
      env.PATH = path.join(base, 'no-node-on-path');
    }
    const result = spawnSync(isNative ? binary : process.execPath,
      [...(isNative ? ['contextdb'] : oracle), ...args, '--workspace', workspace],
      { cwd: root, env, encoding: 'utf8', windowsHide: true, timeout: 20000 });
    assert.equal(result.error, undefined, result.error?.message);
    return { status: result.status, stdout: raw || result.status !== 0 ? result.stdout : JSON.parse(result.stdout), stderr: result.stderr };
  }
  return {
    base, native, existing,
    async compare(args, raw = false) {
      const actual = run(native, true, args, raw);
      const expected = run(existing, false, args, raw);
      assert.equal(actual.status, expected.status, `${args.join(' ')}: ${actual.stderr} / ${expected.stderr}`);
      assert.equal(actual.status, 0, actual.stderr);
      if (raw) {
        const scrub = (value, workspace) => value.replaceAll(workspace, '<workspace>')
          .replace(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\.\d{3}Z/gu, '<time>');
        assert.equal(scrub(actual.stdout, native), scrub(expected.stdout, existing));
      } else assert.deepEqual(normalized(actual.stdout, native), normalized(expected.stdout, existing));
      return actual.stdout;
    },
    failure(args, message) {
      const actual = run(native, true, args, true);
      const expected = run(existing, false, args, true);
      assert.equal(actual.status, 1);
      assert.equal(actual.status, expected.status);
      assert.equal(actual.stdout, expected.stdout);
      assert.ok(actual.stderr.includes(message), actual.stderr);
      assert.equal(actual.stderr, expected.stderr);
    },
  };
}

for (const legacy of [false, true]) {
  test(`native ContextDB CLI retains ${legacy ? 'legacy' : 'current'} data and every one-shot verb`, async t => {
    const f = await fixture(t, legacy);
    await f.compare(['init']);
    await f.compare(['session:new', '--agent', 'fixture', '--project', 'fixture', '--goal', 'deployment continuity', '--session-id', 'fixture', '--tags', 'Go,中文']);
    await f.compare(['session:latest', '--agent', 'fixture', '--project', 'fixture']);
    const event = ['event:add', '--session', 'fixture', '--role', 'user', '--text', 'deployment 文章发布 evidence', '--refs', 'README.md, src/a.ts,README.md', '--turn-id', 'turn-1', '--turn-type', 'main', '--outcome', 'success'];
    await f.compare(event);
    await f.compare(event); // actual public dedup: sequence remains one
    await f.compare(['event:add', '--session', 'fixture', '--role', 'assistant', '--text', 'deployment completed', '--kind', 'result']);
    await f.compare(['checkpoint', '--session', 'fixture', '--summary', 'deployment checked ✅', '--status', 'done', '--next', 'inspect|ship', '--artifacts', 'README.md|src/a.ts', '--verify-result', 'passed', '--verify-evidence', 'local test', '--retry-count', '2', '--elapsed-ms', '12.5', '--cost-usd', '0.2']);
    await f.compare(['event:get', '--id', 'fixture#1']);
    for (const scope of ['events', 'checkpoints', 'all']) {
      await f.compare(['search', '--query', 'deployment', '--scope', scope, '--semantic', '--explain', '--limit', '3']);
    }
    await f.compare(['search', '--query', 'deployment', '--refs', 'README.md', '--role', 'user']);
    await f.compare(['recall:sessions', '--query', 'deployment', '--explain-score']);
    await f.compare(['timeline', '--session', 'fixture']);
    await f.compare(['genealogy', '--project', 'fixture', '--include-events', '--json']);
    await f.compare(['context:pack', '--session', 'fixture', '--token-strategy', 'balanced', '--token-budget', '900', '--stdout'], true);
    await f.compare(['context:pack', '--session', 'fixture', '--recall', 'tail', '--no-dedupe', '--stdout'], true);
    await f.compare(['hygiene:status']);
    await f.compare(['hygiene:prune-noise', '--dry-run']);
    await f.compare(['hygiene:compact', '--dry-run']);
    await f.compare(['index:sync', '--force', '--stats']);
    await f.compare(['index:rebuild']);
    await f.compare(['genealogy:serve', '--smoke', '--project', 'fixture', '--assets-root', root]);
    f.failure(['event:add', '--session', 'fixture'], 'Missing required option --role');
    f.failure(['hygiene:compact'], '--dry-run only');
    f.failure(['unsupported-command'], 'Unknown command: unsupported-command');

    const relative = legacy ? 'memory/context-db' : '.aios/context-db';
    for (const name of ['meta.json', 'state.json', 'continuity.json']) {
      const actual = JSON.parse(await readFile(path.join(f.native, relative, 'sessions/fixture', name), 'utf8'));
      const expected = JSON.parse(await readFile(path.join(f.existing, relative, 'sessions/fixture', name), 'utf8'));
      assert.deepEqual(normalized(actual, f.native), normalized(expected, f.existing));
    }
  });
}

test('native ContextDB preserves Unicode17 search explanations and hygiene classification', async t => {
  const f = await fixture(t);
  await f.compare(['init']);
  await f.compare(['session:new', '--agent', 'fixture', '--project', 'fixture', '--goal', 'Unicode compatibility', '--session-id', 'unicode17']);
  const query = 'compatneedle \ua7cb\u1c89\ua7cc\ua7da \u{16ea0}\u{16ea1} \u{2ebf0}\u{2ebf1}';
  await f.compare(['event:add', '--session', 'unicode17', '--role', 'user', '--text', query]);
  await f.compare(['event:add', '--session', 'unicode17', '--role', 'assistant', '--text', '\u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1} \u{16ea0}\u{16ea1}']);
  await f.compare(['search', '--query', query, '--semantic', '--explain']);
  await f.compare(['recall:sessions', '--query', query, '--explain-score']);
  await f.compare(['hygiene:status']);
});

test('native ContextDB genealogy serves over real HTTP and stops its owned listener', async t => {
  const f = await fixture(t);
  const child = spawn(binary, ['contextdb', 'genealogy:serve', '--workspace', f.native, '--assets-root', root, '--project', 'fixture', '--port', '0', '--no-open'], {
    cwd: root, stdio: ['ignore', 'pipe', 'pipe'], windowsHide: true,
    env: { ...process.env, AIOS_HOME: f.base, AIOS_PROJECT_STATE_DIR: '', AIOS_NO_WORKSPACE_REGISTRY: '1' },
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
    }, response => {
      let body = '';
      response.setEncoding('utf8');
      response.on('data', chunk => { body += chunk; });
      response.once('end', () => resolve({ status: response.statusCode, body, allowOrigin: response.headers['access-control-allow-origin'] }));
    });
    request.once('error', reject);
    request.once('timeout', () => request.destroy(new Error('Duplicate Origin request timed out')));
    request.end();
  });
  assert.deepEqual(duplicate, { status: 403, body: 'Forbidden origin', allowOrigin: undefined });
});
