import fs from 'node:fs';
import path from 'node:path';
import { spawn, spawnSync } from 'node:child_process';
import { resolveInsideWorkspace } from '../policy.mjs';
import { buildAccelerationSystemPrompt } from '../acceleration-policy.mjs';

const profiles = {
  claude: ['-p', '--tools', '', '--strict-mcp-config', '--setting-sources', 'user',
    '--disable-slash-commands', '--no-session-persistence', '--output-format', 'json'],
  codex: ['exec', '--sandbox', 'read-only', '--ephemeral', '--ignore-user-config',
    '--disable', 'shell_tool', '--disable', 'unified_exec', '--json', '-'],
};

function locate(id) {
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    if (!path.isAbsolute(dir)) continue;
    const names = process.platform === 'win32' ? [id + '.exe'] : [id];
    if (process.platform === 'win32' && id === 'claude') {
      names.push('node_modules/@anthropic-ai/claude-code/bin/claude.exe');
    }
    for (const name of names) {
      const candidate = path.join(dir, name);
      if (fs.statSync(candidate, { throwIfNoEntry: false })?.isFile()) return fs.realpathSync(candidate);
    }
  }
}

export function discoverClients() {
  return Object.entries(profiles).map(([id, args]) => {
    const command = locate(id);
    const base = { id, source: 'builtin', command, args, permissionSeam: 'host-files-v1' };
    if (!command) return { ...base, admitted: false, reason: 'client-not-installed' };
    const help = spawnSync(command, id === 'codex' ? ['exec', '--help'] : ['--help'],
      { encoding: 'utf8', timeout: 5000, windowsHide: true });
    const verified = help.status === 0 && args.filter(a => a.startsWith('--')).every(a => help.stdout.includes(a));
    return { ...base, verified, admitted: verified, reason: verified ? '' : 'client-flags-unsupported' };
  });
}

export function publicWorkers(workers) {
  return workers.map(({ id, admitted, reason, source }) => ({ id, admitted, reason, source }));
}

export function safeFile(root, name) {
  if (typeof name !== 'string' || !name || name.length > 300 || /[:\\\0]/.test(name) ||
    name.split('/').some(part => !part || part.startsWith('.') || /[. ]$/.test(part))) {
    throw new Error('invalid-project-file');
  }
  let file = root;
  for (const part of name.split('/')) {
    file = path.join(file, part);
    const stat = fs.lstatSync(file, { throwIfNoEntry: false });
    if (stat && (!stat.isDirectory() && (!stat.isFile() || stat.nlink !== 1))) throw new Error('unsafe-project-file');
  }
  if (!resolveInsideWorkspace(root, name)) throw new Error('outside-project');
  return file;
}

function request(task) {
  const files = task.files.map(name => {
    const file = safeFile(task.workspace, name);
    if (!fs.statSync(file).isFile() || fs.statSync(file).size > 64000) throw new Error('invalid-input-file');
    return { path: name, content: fs.readFileSync(file, 'utf8') };
  });
  const accelerationPrompt = buildAccelerationSystemPrompt(task.accelerationPolicy);
  return 'Do not invoke tools. Answer this task using provided data. Return only JSON ' +
    '{"summary":"answer in user language","writes":[{"path":"relative/file","content":"complete new text"}]}. ' +
    'Use writes only if requested. Only update supplied files or create new files. No dot paths. ' +
    'If a check was requested, propose a single extra JSON field command, an array chosen from ' +
    '["git","status","--short"], ["git","diff","--stat"], ["git","diff","--check"], ' +
    '["node","--check","relative-file.js"]. The user must approve separately. Never claim the check ran.\n' +
    (task.threadId && task.workerId === 'codex'
      ? 'For a full project regression request, return "command":["npm","run","test:regression"] with "writes":[] and a short summary requesting approval. AIOS runs the current project only after the user approves.\n'
      : '') +
    (accelerationPrompt ? `\n${accelerationPrompt}\n` : '') +
    JSON.stringify({ task: task.prompt, files, conversation:task.context });
}

function answerText(id, output) {
  let answer;
  if (id === 'claude') {
    const data = JSON.parse(output);
    if (data.is_error) throw new Error('claude-error');
    answer = data.result;
  } else {
    for (const line of output.trim().split('\n')) {
      const event = JSON.parse(line);
      if (event.type === 'item.completed' && event.item?.type === 'agent_message') answer = event.item.text;
    }
  }
  if (typeof answer !== 'string' || !answer.trim()) throw new Error('empty-client-reply');
  return answer.trim();
}

function decode(id, output) {
  const answer = answerText(id, output);
  const payload = JSON.parse(answer.replace(/^`{3}(?:json)?\s*/i, '').replace(/\s*`{3}$/, ''));
  if (!payload?.summary || typeof payload.summary !== 'string' || !Array.isArray(payload.writes ?? [])) {
    throw new Error('invalid-client-answer');
  }
  return payload;
}

async function query(worker, task, running, input) {
  const args = [...worker.args];
  if (worker.id === 'claude' && task.model && task.model!=='default') args.push('--model', task.model);
  const env = { ...process.env };
  delete env.AIOS_UI_TOKEN;
  const child = spawn(worker.command, args, {
    cwd: task.workspace, env, windowsHide: true, stdio: ['pipe', 'pipe', 'ignore'],
  });
  running.set(task.id, child);
  let output = '';
  let failure;
  function stop(reason) { failure = reason; child.kill(); }
  const deadline = setTimeout(() => stop('client-timeout'), 180000);
  child.stdout.setEncoding('utf8');
  child.stdout.on('data', chunk => {
    if (failure) return;
    output += chunk;
    if (output.length > 1024 * 1024) stop('client-output-limit');
  });
  child.stdin.on('error', () => {});
  try {
    await new Promise((resolve, reject) => {
      child.once('error', () => reject(new Error('client-launch-failed')));
      child.once('close', code => code === 0 && !failure ? resolve() : reject(new Error(failure || 'client-exited-' + code)));
      child.stdin.end(input + '\n');
    });
  } finally {
    clearTimeout(deadline);
    if (running.get(task.id) === child) running.delete(task.id);
  }
  return output;
}

export async function chatClient(worker, task, running, input) {
  const output = await query(worker, task, running, input);
  return answerText(worker.id, output);
}

export async function runClient(worker, task, running, emit) {
  const output = await query(worker, task, running, request(task));
  if (task.interrupted) return;
  let payload;
  try { payload = decode(worker.id, output); } catch { throw new Error('invalid-client-response'); }
  const writes = payload.writes ?? [];
  if (writes.length > 12) throw new Error('too-many-files');
  const seen = new Set();
  for (const change of writes) {
    const target = safeFile(task.workspace, change.path);
    const key = target.toLowerCase();
    if (seen.has(key)) throw new Error('duplicate-file-change');
    seen.add(key);
    if (typeof change.content !== 'string' || (fs.existsSync(target) && !task.files.includes(change.path))) {
      throw new Error('undeclared-file-change');
    }
  }
  await emit({ type: 'checkpoint', message: '已收到客户端结果，校验通过，共 ' + writes.length + ' 项文件变更' });
  for (const change of writes) {
    await emit({ type: 'action', kind: 'write-file', path: change.path, content: change.content });
    if (!task.actions.at(-1)?.outcome?.ok) throw new Error('file-update-failed');
  }
  await emit({ type: 'result', summary: payload.summary, command: payload.command });
}
