import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';
import readline from 'node:readline';

const [mode, dir, nonce] = process.argv.slice(2);
if (!dir || !/^[a-f0-9]{24}$/.test(nonce || '')) throw new Error('synthetic fixture identity required');
const sidecar = path.join(dir, 'events.jsonl');
const record = (event) => fs.appendFileSync(sidecar, `${JSON.stringify({ nonce, pid: process.pid,
  ppid: process.ppid, mode, ...event })}\n`);
const finish = (code = 0) => { record({ type: 'exiting', code }); process.exit(code); };
record({ type: 'started', argv: process.argv.slice(2), cwd: process.cwd() });
const safety = setTimeout(() => finish(90), 15000);

if (mode === 'grandchild') {
  const stop = path.join(dir, `stop-${nonce}`);
  const watcher = fs.watch(dir, () => {
    if (fs.existsSync(stop) && fs.readFileSync(stop, 'utf8') === nonce) {
      watcher.close(); clearTimeout(safety); finish(0);
    }
  });
  record({ type: 'grandchild-ready' });
} else if (mode === 'normal-grandchild' || mode === 'timeout-json') {
  let readyWatcher;
  const finishWhenReady = () => {
    const lines = fs.readFileSync(sidecar, 'utf8').split(/\r?\n/).filter(Boolean).map((v) => JSON.parse(v));
    if (lines.some((e) => e.nonce === nonce && e.type === 'grandchild-ready')) {
      readyWatcher?.close(); finish(0);
    }
  };
  if (mode === 'normal-grandchild') readyWatcher = fs.watch(dir, finishWhenReady);
  const descendant = spawn(process.execPath, [import.meta.filename, 'grandchild', dir, nonce], {
    cwd: dir, env: process.env, windowsHide: true, detached: true, stdio: ['ignore', 'inherit', 'inherit'],
  });
  descendant.once('spawn', () => {
    record({ type: 'grandchild-spawned', childPid: descendant.pid });
    process.stdout.write('{"schemaVersion":1,"status":"completed","summary":"synthetic valid handoff"}\n');
    process.stderr.write('synthetic diagnostic\n');
    if (mode === 'normal-grandchild') finishWhenReady();
  });
  descendant.on('error', (error) => record({ type: 'grandchild-start-error', code: error.code, message: error.message }));
} else if (mode === 'output-until-cancel') {
  process.stdout.write('synthetic output before cancellation\n');
  process.stderr.write('separate synthetic stderr\n');
  record({ type: 'output-ready' });
} else if (mode === 'rpc') {
  const input = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
  const emit = (v) => process.stdout.write(`${JSON.stringify(v)}\n`);
  input.on('line', (line) => {
    const req = JSON.parse(line);
    record({ type: 'rpc-command', commandType: req.type, id: req.id });
    if (req.type === 'get_state') return; // deterministic outstanding waiter for close scenario
    if (req.type === 'extension_ui_response') { record({ type: 'ui-result', value: req }); return; }
    if (req.type === 'prompt') {
      emit({ type: 'extension_ui_request', id: 'synthetic-ui', method: 'confirm', title: 'fixture' });
      emit({ type: 'response', id: req.id, success: true });
      record({ type: 'prompt-accepted' });
      return;
    }
    emit({ type: 'response', id: req.id, success: true,
      data: req.type === 'get_last_assistant_text' ? { text: '{"outcome":"noop","summary":"fixture"}' } : {} });
  });
  const watcher = fs.watch(dir, () => {
    const settled = path.join(dir, `settle-${nonce}`);
    if (fs.existsSync(settled)) { fs.rmSync(settled); emit({ type: 'agent_settled' }); }
  });
  input.on('close', () => { watcher.close(); clearTimeout(safety); finish(0); });
  record({ type: 'rpc-ready' });
} else if (mode === 'leaf') {
  process.stdout.write('{"outcome":"noop","summary":"synthetic leaf"}\n');
  process.stderr.write('synthetic leaf stderr\n');
  clearTimeout(safety); finish(0);
} else if (mode === 'sentinel') {
  record({ type: 'sentinel-ready' });
} else {
  clearTimeout(safety); throw new Error(`Unknown fixture mode: ${mode}`);
}
