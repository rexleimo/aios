import { execFile } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
const EXTS = new Set(['.js', '.mjs', '.cjs']);
const GIT_COMMANDS = [['git', 'status', '--short'], ['git', 'diff', '--check'], ['git', 'diff', '--stat']];
const NULL_DEV = process.platform === 'win32' ? 'NUL' : '/dev/null';
const same = (a, b) => a.length === b.length && a.every((v, i) => v === b[i]);
const inside = (root, p) => {
  const n = (x) => (process.platform === 'win32' ? x.toLowerCase() : x);
  const rel = path.relative(n(root), n(p));
  return rel === '' || (rel !== '..' && !rel.startsWith('..' + path.sep) && !path.isAbsolute(rel));
};
const realDir = (workspace) => {
  if (typeof workspace !== 'string' || !workspace) throw new Error('invalid workspace');
  const root = fs.realpathSync(path.resolve(workspace));
  if (!fs.statSync(root).isDirectory()) throw new Error('workspace not directory');
  return root;
};
const absDir = (d) => (process.platform === 'win32' ? /^(?:[A-Za-z]:[\\/]|\\\\)/.test(d) : d.startsWith('/'));
function gitPath(root) {
  const name = process.platform === 'win32' ? 'git.exe' : 'git';
  for (const raw of (process.env.PATH || '').split(path.delimiter)) {
    const dir = raw.trim().replace(/^"|"$/g, '');
    if (!dir || !absDir(dir)) continue;
    let real;
    try { real = fs.realpathSync(dir); } catch { continue; }
    try { if (!fs.statSync(real).isDirectory() || inside(root, real)) continue; } catch { continue; }
    const cand = path.join(real, name);
    try {
      const st = fs.lstatSync(cand);
      if (!st.isFile() && !st.isSymbolicLink()) continue;
      const rc = fs.realpathSync(cand);
      if (inside(root, rc) || !fs.statSync(rc).isFile()) continue;
      return rc;
    } catch { continue; }
  }
  throw new Error('git not found outside workspace');
}
function checkFile(root, rel) {
  if (typeof rel !== 'string' || !rel || rel.includes('\0') || rel.startsWith('-')) throw new Error('invalid file');
  if (path.isAbsolute(rel) || path.win32.isAbsolute(rel) || path.posix.isAbsolute(rel) || rel.includes(':')) throw new Error('invalid file');
  if (!EXTS.has(path.extname(rel).toLowerCase())) throw new Error('invalid file');
  const parts = rel.split(/[\\/]+/).filter((s) => s !== '' && s !== '.');
  if (!parts.length || parts.some(s => s.startsWith('.') || /[. ]$/.test(s))) throw new Error('invalid file');
  let cur = root;
  for (let i = 0; i < parts.length; i++) {
    cur = path.join(cur, parts[i]);
    const st = fs.lstatSync(cur);
    if (st.isSymbolicLink()) throw new Error('symlink rejected');
    if (i === parts.length - 1 ? (!st.isFile() || st.nlink !== 1) : !st.isDirectory()) throw new Error('invalid file type');
  }
  if (!inside(root, fs.realpathSync(cur))) throw new Error('outside workspace');
  return cur;
}
function baseEnv(exe, extra) {
  const env = { PATH: path.dirname(exe), LC_ALL: 'C', LANG: 'C', ...extra };
  if (process.platform === 'win32') env.SystemRoot = process.env.SystemRoot || 'C:\\Windows';
  return env;
}
export function commandSpec(command, workspace) {
  const root = realDir(workspace);
  if (!Array.isArray(command) || !Array.from(command).every((v) => typeof v === 'string')) throw new Error('invalid command');
  if (command.length === 3 && command[0] === 'node' && command[1] === '--check') {
    const rel = checkFile(root, command[2]);
    const exe = fs.realpathSync(path.resolve(process.execPath));
    if (inside(root, exe) || !fs.statSync(exe).isFile()) throw new Error('invalid node executable');
    return { file: exe, args: ['--check', rel], cwd: root, env: baseEnv(exe, {}) };
  }
  const preset = GIT_COMMANDS.find((c) => same(c, command));
  if (!preset) throw new Error('command not allowed');
  const git = gitPath(root);
  const common = ['-c', 'core.fsmonitor=false', '-c', `core.hooksPath=${NULL_DEV}`, '--no-pager'];
  const args = preset[1] === 'diff'
    ? [...common, 'diff', '--no-ext-diff', '--no-textconv', preset[2]]
    : [...common, 'status', '--short'];
  const env = baseEnv(git, {
    GIT_CONFIG_NOSYSTEM: '1', GIT_CONFIG_SYSTEM: NULL_DEV, GIT_CONFIG_GLOBAL: NULL_DEV,
    GIT_PAGER: 'cat', PAGER: 'cat', GIT_TERMINAL_PROMPT: '0', GIT_OPTIONAL_LOCKS: '0',
  });
  return { file: git, args, cwd: root, env };
}
export async function executeCheck(command, workspace) {
  const spec = commandSpec(command, workspace);
  return await new Promise((resolve) => {
    execFile(spec.file, spec.args, {
      cwd: spec.cwd, env: spec.env, shell: false, windowsHide: true, encoding: 'utf8',
      maxBuffer: 65536, timeout: 10000, killSignal: 'SIGKILL',
    }, (error, stdout, stderr) => {
      const status = error ? (typeof error.code === 'number' ? error.code : null) : 0;
      resolve({ ok: !error && status === 0, status, stdout: typeof stdout === 'string' ? stdout : '', stderr: typeof stderr === 'string' ? stderr : '' });
    });
  });
}
