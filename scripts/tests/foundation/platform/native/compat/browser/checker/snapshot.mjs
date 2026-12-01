import fs from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';

export const sha256 = bytes => crypto.createHash('sha256').update(bytes).digest('hex');

export async function findRoot(start) {
  let directory = path.resolve(start);
  for (;;) {
    try {
      await fs.access(path.join(directory, 'packages/aios-native/go.mod'));
      await fs.access(path.join(directory, 'package.json'));
      return directory;
    } catch {
      const parent = path.dirname(directory);
      if (parent === directory) throw new Error('current repository root not found');
      directory = parent;
    }
  }
}

export async function tree(directory, predicate = () => true) {
  const result = [];
  async function walk(current) {
    for (const entry of await fs.readdir(current, { withFileTypes: true })) {
      if (['.git', 'node_modules', 'dist', '.cache'].includes(entry.name)) continue;
      const file = path.join(current, entry.name);
      if (entry.isSymbolicLink()) throw new Error(`unbound symlink input: ${file}`);
      if (entry.isDirectory()) await walk(file);
      else if (entry.isFile() && predicate(file)) result.push({ file, sha256: sha256(await fs.readFile(file)) });
    }
  }
  await walk(directory);
  return result.sort((left, right) => left.file.localeCompare(right.file));
}

export async function sourceInputs(root, tests) {
  return {
    module: await tree(path.join(root, 'packages/aios-native'), file => /\.(go|mod|sum|h|c|json|mjs|js|gz|txt)$/.test(file) && !/\.exe$/.test(file)),
    tests: await tree(tests),
    node: { path: process.execPath, sha256: sha256(await fs.readFile(process.execPath)), version: process.version },
  };
}

export async function executable(name) {
  const paths = Object.entries(process.env).find(([key]) => key.toUpperCase() === 'PATH')?.[1] ?? '';
  const extensions = process.platform === 'win32' ? ['.exe'] : [''];
  for (const directory of paths.split(path.delimiter)) for (const extension of extensions) {
    const candidate = path.resolve(directory, name + extension);
    try { await fs.access(candidate); return candidate; } catch {}
  }
  throw new Error(`required tool not found: ${name}`);
}
