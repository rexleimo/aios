// Test the assertion/fixture boundaries only. Never execute Go or fake Go business.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { hash, bind, relativeFile, uniqueRecord, verifyProtected, planning } from '../../../../../../../../../.aios/planning/go-native/debug-native-public-files.mjs';
import { frozenAssertions, assessClosed } from './debug-native-public-contract.mjs';
import { parseGoList } from './debug-native-public-artifact.mjs';
import { freshOwned, isolatedEnvironment, decodeStdout, cleanupOwned } from './debug-native-public-fixture.mjs';

export async function controlFixtures(history) {
  const assertions = await frozenAssertions(history), observations = [];
  const profile = assertions.contract.profile;
  const stats = { totalLogs: 0, totalTraces: 0, errorCount: 0, levelCounts: { debug: 0, info: 0, warn: 0, error: 0, fatal: 0 }, recentErrors: [] };
  const frames = [
    { jsonrpc: '2.0', id: 1, result: { protocolVersion: profile.latestProtocolVersion, capabilities: profile.capabilities, serverInfo: { name: profile.name, version: profile.version } } },
    { jsonrpc: '2.0', id: 2, result: { tools: assertions.contract.mcpTools } },
    { jsonrpc: '2.0', id: 3, result: { content: [{ type: 'text', text: JSON.stringify(stats) }] } },
  ];
  const encode = value => Buffer.from(value.map(frame => JSON.stringify(frame)).join('\n') + '\n');
  const controlRun = { exitCode: 0, infrastructureError: null, timedOut: false, joined: true, signal: null };
  function observe(id, body) { body(); observations.push({ id, status: 'PASS_CONTROL_ONLY_NOT_NATIVE' }); }
  observe('positive-canonical-frames', () => assert.equal(assessClosed(assertions, controlRun, decodeStdout(encode(frames))).exitCode, 0));
  observe('completion-order-not-strengthened', () => assert.equal(assessClosed(assertions, controlRun, decodeStdout(encode([frames[2], frames[0], frames[1]]))).exitCode, 0));
  for (const [id, mutate] of [
    ['wrong-declaration', rows => { rows[0].result.serverInfo.version = 'wrong'; }],
    ['missing-tool', rows => { rows[1].result.tools.pop(); }],
    ['tool-order', rows => { rows[1].result.tools.reverse(); }],
    ['schema-default', rows => { rows[1].result.tools[0].inputSchema.properties.limit.default = 123; }],
    ['wrong-store-stats', rows => { rows[2].result.content[0].text = '{}'; }],
    ['duplicate-response', rows => { rows.push(rows[2]); }],
  ]) observe(id, () => {
    const altered = structuredClone(frames); mutate(altered);
    assert.equal(assessClosed(assertions, controlRun, decodeStdout(encode(altered))).exitCode, 1);
  });
  observe('absent-public-response', () => assert.equal(assessClosed(assertions, { ...controlRun, exitCode: 2 }, decodeStdout(Buffer.alloc(0))).exitCode, 1));
  for (const [id, value] of [['json-null-response', null], ['json-array-response', []], ['json-number-response', 7], ['json-string-response', 'text']]) observe(id, () => {
    assert.equal(assessClosed(assertions, controlRun, decodeStdout(encode([value]))).exitCode, 1);
  });
  for (const [id, patch] of [['timeout-infra', { timedOut: true }], ['unjoined-infra', { joined: false }], ['spawn-infra', { infrastructureError: { code: 'ENOENT' } }]]) observe(id, () => assert.equal(assessClosed(assertions, { ...controlRun, ...patch }, decodeStdout(encode(frames))).exitCode, 2));
  observe('partial-tail-not-accepted', () => assert.equal(assessClosed(assertions, controlRun, decodeStdout(Buffer.concat([encode(frames), Buffer.from('{}')]))).exitCode, 1));
  observe('non-json-not-accepted', () => assert.equal(assessClosed(assertions, controlRun, decodeStdout(Buffer.concat([encode(frames), Buffer.from('bad\n')]))).exitCode, 1));
  observe('invalid-utf8-not-accepted', () => assert.equal(decodeStdout(Buffer.from([255, 10])).utf8Stable, false));
  observe('compiled-list-parser', () => {
    const text = '{"ImportPath":"one","Quoted":"}\\\"{"}\n{"ImportPath":"two"}\n';
    assert.deepEqual(parseGoList(text).map(pkg => pkg.ImportPath), ['one', 'two']);
    assert.throws(() => parseGoList('{"x":'), /incomplete/u);
  });
  observe('root-escape-rejected', () => assert.throws(() => relativeFile(planning, '../not-owned'), /escapes/u));
  const owned = freshOwned();
  let cleanup;
  try {
    observe('no-node-isolated-env', () => {
      const env = isolatedEnvironment(owned.directory);
      assert.equal(env.PATH, path.join(owned.directory, 'no-node-path'));
      assert.deepEqual(fs.readdirSync(env.PATH), []);
      assert.ok(!('NODE_OPTIONS' in env)); assert.ok(!('OPENAI_API_KEY' in env));
      assert.equal(env.HOME, path.join(owned.directory, 'home'));
    });
    observe('exclusive-output-does-not-overwrite', () => {
      const file = path.join(owned.directory, 'exclusive.txt');
      fs.writeFileSync(file, 'first', { flag: 'wx' });
      assert.throws(() => fs.writeFileSync(file, 'second', { flag: 'wx' }), { code: 'EEXIST' });
      assert.equal(hash(fs.readFileSync(file)), hash('first'));
    });
  } finally { cleanup = await cleanupOwned(owned); }
  assert.equal(cleanup.removed, true);
  assert.equal(fs.existsSync(owned.directory), false);
  verifyProtected(history);
  return { kind: 'debug-native.closed-checker-controls.v1', observations, assertionsBinding: assertions.bindings, cleanup,
    actualGoExecuted: false, shellExecuted: false, sockets: 0, businessSubstitution: false, claim: 'ASSERTION_AND_FIXTURE_CONTROLS_ONLY', valid: true };
}
