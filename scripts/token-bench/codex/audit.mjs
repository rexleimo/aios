import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import assert from 'node:assert/strict';
import { independentExamples, matrix, tasks } from './cases.mjs';
import { grade, sources } from './grade.mjs';

const hash = data => createHash('sha256').update(data).digest('hex');
const digest = value => hash(JSON.stringify(value));
const read = file => fs.readFileSync(file, 'utf8');
const json = file => JSON.parse(read(file));
const rows = file => read(file).trim().split('\n').filter(Boolean).map(line => JSON.parse(line));
function rex(dir, calls, prompt, files) {
  const state = path.join(dir, 'project', '.rex-harness');
  const load = (...args) => json(path.join(state, ...args));
  const last = calls.at(-1);
  if (last?.action !== 'submit' || last.status !== 'completed') return null;
  const id = last.workflowId;
  assert.equal(path.basename(id), id);
  const w = load('activations', id + '.json');
  assert.equal(w.workflowActivationId, id);
  assert.equal(w.status, 'completed');
  assert.equal(w.currentCommand, null);
  assert.equal(w.reviewVerdict.verdict, 'pass');
  const activation = w.activationHistory.at(-1).activationId;
  const ledger = rows(path.join(state, 'evidence', id + '.ndjson')).at(-1);
  assert.equal(ledger.activationId, activation);
  assert.deepEqual(ledger.evidence.map(e => e.kind).sort(), ['spec-review-recorded', 'standards-review-recorded']);
  const ref = w.reviewVerdict.diffRef;
  const note = load('assessment-' + activation + '.json');
  assert.ok(read(path.join(dir, 'codex.err')).includes('Rex delivery completed ' + id + ' ' + ref));
  assert.ok(w.reviewVerdict.evidenceRefs.includes('sha256:' + digest(note)));
  const snap = load('review-snapshots', ref.split(':')[1] + '.json');
  assert.equal(ref, 'review-snapshot:' + digest(snap));
  assert.equal(note.inputRef, ref);
  assert.equal(snap.request.digest, hash(prompt));
  assert.equal(snap.request.parts.length, new Set(snap.tests.acceptance.map(item => item.criterion)).size);
  let offset = 0;
  for (const part of snap.request.parts) {
    assert.equal(hash(prompt.slice(offset, offset + part.length)), part.digest);
    offset += part.length;
  }
  assert.equal(offset, prompt.length);
  for (const src of snap.tests.sources) {
    assert.equal(hash(files[path.normalize(src.name)]), src.sha256);
  }
  const receipt = load('receipts', note.receiptRef.split(':')[1] + '.json');
  const proof = load('receipts', 'review-' + activation + '.json');
  assert.equal(receipt.exitCode, 0);
  assert.equal(proof.ref, note.receiptRef);
  assert.equal(proof.inputRef, ref);
  assert.equal(hash(proof.output), receipt.stdoutSha256);
  assert.equal(note.receiptDigest, digest(receipt));
  const exampleFile = path.join(dir, 'examples.json');
  if (fs.existsSync(exampleFile)) {
    const batch = json(exampleFile);
    assert.equal(batch.requestDigest, snap.request.digest);
    const expected = independentExamples(json(path.join(dir, 'trial.json')).task);
    assert.equal(snap.request.examples, digest(expected));
    assert.equal(receipt.independentSha256, digest([activation, ref, proof.independent]));
    assert.equal(proof.independent.status, 0);
    assert.deepEqual(JSON.parse(proof.independent.output), expected.map(({ args, export: fn, file, ...value }) => value));
    const total = expected.length;
    assert.deepEqual(note.coverage.independent, { status: 'passed', total, passed: total });
  }
  const { passed } = JSON.parse(proof.output);
  for (const item of snap.tests.acceptance) {
    assert.equal(passed.filter(t => t.file === item.testFile && t.name === item.testName).length, 1);
  }
  return { id, activation, ref, paths: snap.paths, testsOutsideDiff: snap.tests.sources.map(t => t.name)
    .filter(file => !snap.paths.includes(file)), receipt: note.receiptRef, parts: snap.request.parts.length,
    criteria: snap.tests.acceptance, passed, coverage: note.coverage, verdict: w.reviewVerdict.verdict };
}

function delivery(item) {
  const raw = item.result?.content?.[0]?.text;
  const reply = raw ? JSON.parse(raw) : {};
  return { action: item.arguments.action, status: reply.status ?? item.status,
    ...(reply.independent ? { independent: reply.independent } : {}),
    workflowId: reply.workflowId, error: item.error?.message?.slice(-180),
    mapping: item.arguments.acceptance?.map(({ criterion, testFile, testName }) =>
      ({ criterion, testFile, testName })) };
}

function session(dir, events, start) {
  const thread = events.find(e => e.type === 'thread.started')?.thread_id;
  if (!thread) return {};
  const sessions = path.join(dir, 'home', '.codex', 'sessions');
  const log = fs.readdirSync(sessions, { recursive: true }).find(f => f.endsWith(thread + '.jsonl'));
  if (!log) return { thread };
  const entries = rows(path.join(sessions, log));
  const meta = entries.find(e => e.type === 'session_meta').payload;
  const context = entries.find(e => e.type === 'turn_context')?.payload;
  const messages = entries.filter(e => e.type === 'response_item').map(e => e.payload);
  const developer = JSON.stringify(messages.filter(m => m.role === 'developer'));
  const inputs = messages.filter(m => m.role === 'user').flatMap(m => m.content.map(c => c.text));
  const offset = inputs.indexOf(start.prompt);
  const gate = start.gates[0];
  const body = gate && read(path.join(dir, gate.file));
  const sameGate = gate ? hash(body) === gate.after : null;
  const paragraph = body?.split('# Mutation Safety Preflight')[1].trim().split('\n')[0];
  return { thread, version: meta.cli_version, model: context?.model, effort: context?.effort,
    singleRequest: offset >= 0 && inputs.slice(offset + 1).every(v => v.startsWith('<hook_prompt ')),
    hostSkills: developer.includes('/.agents/skills'), gateListed: developer.includes('pre-edit-safety-gate'),
    sameGate, bodyObserved: gate ? messages.some(m => JSON.stringify(m).includes(paragraph)) : null,
    hookPrompts: inputs.filter(v => v.startsWith('<hook_prompt ')).length };
}

// Audit outside the agent home, after login cleanup. Never persist the source session logs.
export function audit(dir) {
  const load = name => json(path.join(dir, name + '.json'));
  const trial = load('trial');
  const end = load('end');
  assert.ok(!fs.existsSync(path.join(dir, 'home', '.codex', 'auth.json')));
  if (!fs.existsSync(path.join(dir, 'start.json'))) return { ...trial, ...end, invalid: 'setup' };
  const start = load('start');
  const events = rows(path.join(dir, 'codex.out'));
  const sessionInfo = session(dir, events, start);
  const items = events.filter(e => e.type === 'item.completed').map(e => e.item);
  const calls = items.filter(i => i.tool === 'aios_delivery').map(delivery);
  const commands = items.filter(i => i.type === 'command_execution').map(i => ({
    status: i.status, exit: i.exit_code, outputBytes: Buffer.byteLength(i.aggregated_output ?? ''),
  }));
  const usage = events.find(e => e.type === 'turn.completed')?.usage;
  const cwd = path.join(dir, 'project');
  const files = sources(cwd);
  const row = { ...trial, ...end, ...sessionInfo, digest: start.digest, started: start.started,
    ms: Date.parse(end.ended) - Date.parse(start.started), agents: start.agents, gates: start.gates,
    usage, calls, commands, files, terminal: events.at(-1)?.type, launchErrors: events.filter(e => e.type === 'error')
      .map(e => { try { return JSON.parse(e.message).error.code; } catch { return 'client-error'; } }) };
  const managed = start.arm !== 'C';
  if (managed) row.init = read(path.join(dir, 'init.out')).split('\n').find(s => s.includes('Codex delivery Git='))?.trim();
  if (start.priorSessions || start.prompt !== tasks[trial.task].prompt ||
      start.digest !== hash(start.prompt) || sessionInfo.hostSkills !== false ||
      !sessionInfo.singleRequest || sessionInfo.model !== trial.model || sessionInfo.effort !== 'high' ||
      sessionInfo.gateListed !== managed || (managed && (!sessionInfo.sameGate ||
        start.gates.some(g => (g.before === g.after) !== (start.arm === 'A')))) ||
      (!managed && (calls.length || start.initialFiles.includes('AGENTS.md')))) row.invalid = 'environment';
  if (managed && end.result === 0) {
    try { row.rex = rex(dir, calls, start.prompt, files); }
    catch (e) { row.rexError = e.code || 'inconsistent-evidence'; }
  }
  if (row.terminal === 'turn.completed' || Object.keys(files).length) row.grade = grade(trial.task, cwd);
  // These fixtures start without tests. A runtime-only test may not travel with the reviewed diff.
  if (row.rex?.testsOutsideDiff.length) {
    row.diffGrade = grade(trial.task, cwd, { paths: row.rex.paths });
    const tests = [...new Set(row.rex.criteria.map(t => t.testFile))];
    row.explicitGrade = grade(trial.task, cwd, { tests });
  }
  return row;
}
