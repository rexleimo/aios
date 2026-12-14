import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { parsePlanArgs } from '../../../../lib/tooling/cli/parse-args/govern/plan.mjs';

const install = fileURLToPath(new URL('../../../../../', import.meta.url));
const cli = path.join(install, 'scripts', 'aios.mjs');

test('the Commander fallback delivers one structured declaration per invocation', () => {
  const parse = (...flags) => parsePlanArgs(['plan', 'auto-gate', ...flags]).options;
  const flags = ['--review-scope', 'commit', '--review-target', 'HEAD', '--review-spec', 'Test Spec.md'];
  assert.deepEqual(parse(...flags).reviewDeclaration, { scope: 'commit', target: 'HEAD', spec: 'Test Spec.md' });
  assert.equal(parse('--message', 'review --review-scope=commit').reviewDeclaration, undefined);
  assert.throws(() => parse(...flags, '--review-target', 'HEAD^'), /duplicate/i);
});

function reviewWorkspace(t) {
  const cwd = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-review-'));
  t.after(() => fs.rmSync(cwd, { recursive: true, force: true, maxRetries: 5 }));
  const git = (...args) => execFileSync('git', [
    '-c', 'user.name=Review Fixture', '-c', 'user.email=fixture@example.invalid',
    '-c', 'commit.gpgsign=false', '-c', 'core.hooksPath=.git/no-hooks', '-c', 'core.autocrlf=false', ...args,
  ], { cwd, encoding: 'utf8' }).trim();
  const run = (args, input, entry = cli) => JSON.parse(execFileSync(process.execPath, [entry, ...args], {
    cwd, input, encoding: 'utf8', stdio: 'pipe',
    env: { ...process.env, AIOS_ROOT_DIR: install, AIOS_REX_ROOT: install, AIOS_PROJECT_ROOT: cwd,
      AIOS_CODEMAP_AUTO_INSTALL: '0' },
  }));
  const write = (name, value) => fs.writeFileSync(path.join(cwd, name), value + '\n');
  git('init', '-q');
  const invoke = (name, fields) => {
    const response = run([], JSON.stringify({
      jsonrpc: '2.0', id: 1, method: 'tools/call',
      params: { name, arguments: { workspace: cwd, client: 'codex', ...fields } },
    }) + '\n', path.join(install, 'scripts', 'aios-mcp-server.mjs'));
    if (response.result.isError) throw new Error(response.result.content[0].text);
    return JSON.parse(response.result.content[0].text);
  };
  return { cwd, run, write, git, invoke };
}

test('AIOS CLI, Codex hook and MCP deliver the same snapshot to the Rex review Provider', (t) => {
  const { cwd, run, write, git, invoke } = reviewWorkspace(t);
  const mcp = (fields) => invoke('aios_plan_auto_gate', fields);
  write('SPEC.md', 'COMMIT_SPEC');
  write('Test Spec.md', 'SPEC_WITH_SPACE');
  git('add', 'SPEC.md', 'Test Spec.md');
  git('commit', '-qm', 'base');
  write('feature.js', 'TARGET_ONLY');
  git('add', 'feature.js');
  git('commit', '-qm', 'target');
  const target = git('rev-parse', 'HEAD');
  write('later.js', 'LATER_COMMIT');
  git('add', 'later.js');
  git('commit', '-qm', 'later');
  write('SPEC.md', 'LOCAL_DRAFT');
  write('new.js', 'NEW_UNTRACKED');

  function snapshotRef(reply) {
    assert.equal(reply.capabilityCommand?.provider?.id, 'rex-code-review');
    const ref = reply.capabilityCommand.triggerEvidenceRefs.find((value) => value.startsWith('review-snapshot:'));
    assert.ok(ref);
    assert.ok((reply.injection || reply.additionalContext).includes(`aios rex review-input --ref ${ref}`));
    return ref;
  }

  const review = (flags, message = 'Review declared Git scope') => run([
    'plan', 'auto-gate', '--client', 'codex', '--explicit-intent', 'review', '--message', message,
    ...flags, '--json',
  ]);
  const hook = (prompt, fields = {}) => run(['plan', 'hook-user-prompt', '--client', 'codex', '--json'],
    JSON.stringify({ client: 'codex', sessionId: 'fixture-review', cwd, prompt, ...fields }));
  const read = (ref) => run(['rex', 'review-input', '--ref', ref]);

  const working = snapshotRef(review(['--review-scope', 'worktree']));
  const hooked = snapshotRef(hook('/review'));
  if (hooked !== working) {
    // CI 只报告偏差字段和夹具路径，不输出补丁正文或本地文档。
    const left = read(working);
    const right = read(hooked);
    const changed = Object.keys({ ...left, ...right }).filter(key =>
      JSON.stringify(left[key]) !== JSON.stringify(right[key]));
    const files = (input) => input.patch.split('\n').filter(line => line.startsWith('diff --git '));
    t.diagnostic(JSON.stringify({ changed, cli: files(left), hook: files(right) }));
  }
  assert.equal(hooked, working);
  assert.match(read(working).patch, /NEW_UNTRACKED/);
  const pinned = snapshotRef(review(['--review-scope', 'commit', '--review-target', target]));
  const typed = { explicitIntent: 'review', reviewDeclaration: { scope: 'commit', target } };
  assert.equal(snapshotRef(hook('Please review this change', typed)), pinned);
  assert.equal(snapshotRef(hook('/review', typed)), pinned);
  assert.equal(snapshotRef(mcp({ message: 'Review this commit', ...typed })), pinned);
  assert.notEqual(pinned, working);
  assert.match(read(pinned).patch, /TARGET_ONLY/);
  assert.doesNotMatch(read(pinned).patch, /NEW_UNTRACKED|LATER_COMMIT|LOCAL_DRAFT/);
  assert.equal(read(pinned).documents.find((doc) => doc.role === 'spec').text, 'COMMIT_SPEC\n');
  const spaced = snapshotRef(hook('ok', {
    ...typed, reviewDeclaration: { ...typed.reviewDeclaration, spec: 'Test Spec.md' },
  }));
  assert.equal(snapshotRef(review(['--review-scope', 'commit', '--review-target', target,
    '--review-spec', 'Test Spec.md'])), spaced);
  assert.equal(read(spaced).documents.find((doc) => doc.role === 'spec').text, 'SPEC_WITH_SPACE\n');
  const inline = `/review --review-scope=commit --review-target=${target}`;
  assert.throws(() => hook(inline), /reviewDeclaration/);
  assert.throws(() => hook(inline, { reviewDeclaration: { scope: 'worktree' } }), /reviewDeclaration/);
  assert.throws(() => review(['--review-scope', 'worktree'], inline), /reviewDeclaration/);
  assert.throws(() => review(['--review-scope', 'commit', '--review-scope', 'worktree']), /duplicate/i);
  assert.throws(() => hook('/debug', typed), /conflict/i);
  assert.throws(() => hook('/review', { reviewDeclaration: null }), /must be an object/);
  assert.throws(() => hook('Review HEAD', { reviewDeclaration: { scope: 'worktree' } }), /explicit review intent/);
  assert.equal(hook('/review HEAD').decision.reason, 'review-requires-diff');
  for (const input of ['/review-other', '/review工作区', 'Please review --review-scope=worktree']) {
    const result = hook(input);
    assert.notEqual(result.decision.reason, 'review-requires-diff');
    assert.notEqual(result.capabilityCommand?.provider?.id, 'rex-code-review');
  }
});

test('an agent can develop, review the actual delta and settle only a verified verdict through MCP', (t) => {
  const { cwd, run, write, git, invoke } = reviewWorkspace(t);
  write('SPEC.md', 'Export enabled(n) returning true for strictly positive numbers.');
  write('draft.mjs', '// unrelated local edit');
  const start = invoke('aios_plan_auto_gate', {
    message: 'Implement the approved predicate', explicitIntent: 'implement', sessionId: 'delivery',
  });
  let command = start.capabilityCommand;
  const submit = (items, fields = {}) => {
    const output = invoke('aios_capability_evidence', {
      activationId: command.activationId, commandToken: command.executionToken,
      evidence: Object.entries(items).map(([kind, refs]) => ({ kind, refs })), ...fields,
    });
    command = output.command ?? output.nextCapability?.command;
    return output;
  };
  const spec = ['artifact:SPEC.md'];
  assert.equal(command.provider.id, 'rex-test-design');
  submit({
    'test-scope-contract-recorded': spec, 'acceptance-test-mapping-recorded': spec, 'test-seam-recorded': spec,
  });
  write('check.mjs', [
    "import assert from 'node:assert/strict';",
    "import { enabled } from './enabled.mjs';",
    'assert.deepEqual([-1, 0, 1].map(enabled), [false, false, true]);',
  ].join('\n'));
  const receipt = () => run(['rex', 'receipt', '--root', cwd, '--', process.execPath, 'check.mjs']);
  const red = receipt();
  assert.notEqual(red.receipt.exitCode, 0);
  const testabilityDecision = {
    kind: 'behavior-delta', decisionRef: 'artifact:check.mjs',
    redCandidate: { publicEntry: 'enabled', setup: 'numbers on either side of zero', command: red.receipt.command,
      expected: 'false false true', observed: 'missing module', failureReason: 'predicate not implemented', receiptRef: red.ref },
  };
  submit({ 'testability-decision-recorded': [testabilityDecision.decisionRef] }, { testabilityDecision });
  assert.equal(command.provider.id, 'rex-tdd');
  submit({ 'failing-test-observed': [red.ref], 'red-failure-reason-recorded': ['artifact:check.mjs'] });
  write('enabled.mjs', 'export const enabled = n => n > 0;');
  git('add', 'enabled.mjs');
  const green = receipt();
  assert.equal(green.receipt.exitCode, 0);
  submit({ 'passing-test-observed': [green.ref], 'implementation-diff-recorded': ['artifact:enabled.mjs'] });
  submit({ 'refactor-check-recorded': [receipt().ref], 'test-diff-review-recorded': ['artifact:check.mjs'] });
  assert.equal(command.provider.id, 'rex-code-review');
  const { inputRef, verdictRef } = command.review;
  const refs = (values) => ({ 'standards-review-recorded': values, 'spec-review-recorded': values });
  assert.throws(() => submit(refs([inputRef])));
  assert.throws(() => submit(refs([inputRef, verdictRef])));
  const snapshot = run(['rex', 'review-input', '--ref', inputRef]);
  assert.match(snapshot.patch, /\+export const enabled = n => n > 0;/);
  assert.match(snapshot.patch, /check.mjs/);
  assert.doesNotMatch(snapshot.patch, /draft.mjs|unrelated local edit/);
  assert.equal(snapshot.documents.find((doc) => doc.role === 'spec').path, 'SPEC.md');
  const verdict = {
    schemaVersion: 1, kind: 'rex.standards-spec-review.v1', status: 'complete',
    diffRef: inputRef, fixedPoint: snapshot.base, specStatus: 'available', specSource: 'SPEC.md',
    standardsFindings: [], specFindings: [], verdict: 'pass',
    evidenceRefs: [inputRef, 'activation:' + command.activationId, green.ref],
  };
  write(verdictRef.slice('artifact:'.length), JSON.stringify(verdict));
  const done = submit(refs([inputRef, verdictRef]));
  assert.equal(done.outcome, 'completed');
  assert.equal(done.nextCapability, null);
  assert.deepEqual(done.artifacts.reviewVerdict, verdict);
});
