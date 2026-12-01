import fs from 'node:fs';
import path from 'node:path';
import { builtinModules } from 'node:module';
import { root, stamp, sha, inventory } from './guard.mjs';
import { sandbox, runOracle, dispose } from './lifetime.mjs';
import { options, projection } from './contract.mjs';

const builtins = new Set(builtinModules.flatMap((v) => [v, `node:${v}`]));
function imports(text) {
  return [...text.matchAll(/^\s*import\s+(?:[\s\S]*?\s+from\s+)?['"]([^'"]+)['"]/gm),
    ...text.matchAll(/^\s*export\s+(?:\{[\s\S]*?\}|\*)\s+from\s+['"]([^'"]+)['"]/gm)]
    .map((m) => m[1]);
}
function packageName(value) { return value.startsWith('@') ? value.split('/').slice(0, 2).join('/') : value.split('/')[0]; }
export function copyAuthor(box) {
  const author = path.join(box.dir, 'author');
  fs.mkdirSync(author);
  const files = new Map();
  const packages = new Set();
  function copy(source, target) {
    if (files.has(target)) return;
    const before = stamp(source);
    fs.mkdirSync(path.dirname(target), { recursive: true }); fs.copyFileSync(source, target);
    if (stamp(target).sha256 !== before.sha256) throw new Error('Node author copy byte mismatch');
    files.set(target, { original: source, target, sha256: before.sha256 });
  }
  function copyPackage(name, caller) {
    const nameOnly = packageName(name);
    if (packages.has(nameOnly)) return;
    let search = path.dirname(caller);
    let source;
    while (true) {
      const candidate = path.join(search, 'node_modules', nameOnly);
      if (fs.existsSync(path.join(candidate, 'package.json'))) { source = candidate; break; }
      const parent = path.dirname(search);
      if (parent === search) throw new Error(`installed author dependency missing: ${nameOnly}`);
      search = parent;
    }
    packages.add(nameOnly);
    const destination = path.join(author, 'node_modules', nameOnly);
    const visit = (relative = '') => {
      for (const e of fs.readdirSync(path.join(source, relative), { withFileTypes: true })) {
        if (e.name.startsWith('.') || ['node_modules', 'test', 'tests', 'docs'].includes(e.name)) continue;
        const p = path.join(relative, e.name);
        if (e.isDirectory()) visit(p);
        else if (e.isFile() && /\.(?:mjs|cjs|js|json|node|wasm|ts)$/.test(e.name)) copy(path.join(source, p), path.join(destination, p));
      }
    };
    visit();
    const manifest = JSON.parse(fs.readFileSync(path.join(source, 'package.json'), 'utf8'));
    for (const dep of Object.keys(manifest.dependencies || {})) copyPackage(dep, path.join(source, 'package.json'));
    // Package code/relative assets are exact bytes; source package metadata preserves its real exports.
  }
  const queue = ['scripts/lib/execution/lifecycle/run/work.mjs', 'scripts/lib/clients/pi/rpc-client.mjs'];
  const seen = new Set();
  copy(path.join(root, 'package.json'), path.join(author, 'package.json'));
  while (queue.length) {
    const relative = queue.shift();
    if (seen.has(relative)) continue;
    seen.add(relative);
    const original = path.join(root, relative);
    if (!fs.existsSync(original)) throw new Error(`author static import missing: ${relative}`);
    copy(original, path.join(author, relative));
    if (!/\.(?:mjs|cjs|js)$/.test(relative)) continue;
    const text = fs.readFileSync(original, 'utf8');
    for (const specifier of imports(text)) {
      if (builtins.has(specifier)) continue;
      if (!specifier.startsWith('.')) { copyPackage(specifier, original); continue; }
      const absolute = path.resolve(path.dirname(original), specifier);
      const rel = path.relative(root, absolute);
      if (rel.startsWith('..') || path.isAbsolute(rel)) throw new Error('author source import escapes project');
      queue.push(rel);
    }
    // Only literal, existing dynamic modules are copied. No synthetic business module or factory is injected.
    for (const match of text.matchAll(/\bimport\(\s*['"]([^'"]+)['"]\s*\)/g)) {
      if (!match[1].startsWith('.')) continue;
      const absolute = path.resolve(path.dirname(original), match[1]);
      if (fs.existsSync(absolute)) queue.push(path.relative(root, absolute));
    }
  }
  const entry = path.join(author, 'observe-work.mjs');
  const program = `import { runWorkCommand } from './scripts/lib/execution/lifecycle/run/work.mjs';\n`
    + `const lines=[];const result=await runWorkCommand(${JSON.stringify(options)},`
    + `{rootDir:process.cwd(),env:process.env,io:{log:(...v)=>lines.push(v.join(' ')),error:(...v)=>lines.push(v.join(' '))}});\n`
    + `process.stdout.write(JSON.stringify({exitCode:result.exitCode,report:result.report,lines})+'\\n');\n`;
  fs.writeFileSync(entry, program);
  return { author, entry, entrySHA256: sha(program), files: [...files.values()], packages: [...packages] };
}
export async function calibrate() {
  const box = sandbox();
  let run;
  try {
    const source = copyAuthor(box);
    run = await runOracle(box, source.entry);
    if (run.exitCode !== 0 || !run.closed || run.timedOut || run.error) throw new Error(`actual copied Node public operation failed: ${run.stderr || run.error}`);
    const result = JSON.parse(run.stdout);
    if (result.exitCode !== 0) throw new Error('Node public entry failed');
    const actual = projection(result.report);
    const stateEffects = { workspace: inventory(box.workspace), profile: inventory(box.profile), bin: inventory(box.bin) };
    const byteProof = source.files.map((f) => ({ ...f,
      originalUnchanged: stamp(f.original).sha256 === f.sha256, copyUnchanged: stamp(f.target).sha256 === f.sha256 }));
    if (!byteProof.every((f) => f.originalUnchanged && f.copyUnchanged)) throw new Error('Node author source/copy drift');
    return { status: 'ACTUAL_COPIED_NODE_PUBLIC_PASS', actual, run, byteProof, stateEffects,
      packageNames: source.packages, generatedEntry: { text: fs.readFileSync(source.entry, 'utf8'), sha256: source.entrySHA256 },
      cleanup: dispose(box, run), limits: 'Public Node SDK operation only; no root native execution or receipt; not Go parity.' };
  } catch (error) {
    const cleanup = dispose(box, run);
    return { status: 'ORACLE_INFRASTRUCTURE_FAILURE', error: error.stack, run, cleanup };
  }
}
