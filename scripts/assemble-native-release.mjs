#!/usr/bin/env node
import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { assembleNativeDistribution, resolveNativeRuntime } from './lib/foundation/platform/native-runtime.mjs';

const hash = bytes => createHash('sha256').update(bytes).digest('hex');
const contained = (directory, filename) => {
  const relative = path.relative(fs.realpathSync(directory), fs.realpathSync(filename));
  return relative !== '' && relative !== '..' && !relative.startsWith(`..${path.sep}`) && !path.isAbsolute(relative);
};
function validateTree(root, directory) {
  for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
    const filename = path.join(directory, entry.name);
    if (entry.isSymbolicLink() || !contained(root, filename)) throw new Error('Target descendant escapes artifact root: ' + filename);
    if (entry.isDirectory()) validateTree(root, filename);
    else if (!entry.isFile()) throw new Error('Unsupported target descendant: ' + filename);
  }
}

function options(argv) {
  let artifacts, output;
  const targets = [];
  for (let index = 0; index < argv.length; index += 2) {
    const flag = argv[index], value = argv[index + 1];
    if (!value || !['--artifacts', '--output', '--target'].includes(flag)) throw new Error('Usage: assemble-native-release.mjs --artifacts <dir> --output <dist/native> --target <platform-arch> ...');
    if (flag === '--artifacts') artifacts = value;
    else if (flag === '--output') output = value;
    else targets.push(value);
  }
  if (!artifacts || !output || !targets.length) throw new Error('Usage: assemble-native-release.mjs --artifacts <dir> --output <dist/native> --target <platform-arch> ...');
  if (new Set(targets).size !== targets.length || targets.some(key => !/^[a-z0-9]+-[a-z0-9]+$/u.test(key))) throw new Error('Invalid or duplicate native target declaration');
  return { artifacts: path.resolve(artifacts), output: path.resolve(output), targets: [...targets].sort() };
}

function run({ artifacts, output, targets }) {
  if (!fs.statSync(artifacts).isDirectory()) throw new Error('Native artifact root must be a directory');
  if (fs.existsSync(output)) throw new Error('Native release output already exists: ' + output);
  const sources = [];
  for (const key of targets) {
    const found = [];
    for (const entry of fs.readdirSync(artifacts, { withFileTypes: true })) {
      if (!entry.isDirectory() || entry.isSymbolicLink()) continue;
      const candidate = path.join(artifacts, entry.name, key);
      if (!fs.existsSync(candidate)) continue;
      if (!fs.lstatSync(candidate).isDirectory() || fs.lstatSync(candidate).isSymbolicLink()) throw new Error('Invalid target directory: ' + candidate);
      if (!contained(path.join(artifacts, entry.name), candidate)) throw new Error('Target escapes artifact root: ' + candidate);
      validateTree(path.join(artifacts, entry.name), candidate);
      found.push(candidate);
    }
    if (!found.length) throw new Error('Missing required native target artifact: ' + key);
    if (found.length > 1) throw new Error('Duplicate native target artifact: ' + key);
    sources.push([key, found[0]]);
  }

  fs.mkdirSync(path.dirname(output), { recursive: true });
  const temporary = fs.mkdtempSync(path.join(path.dirname(output), '.native-aggregation-'));
  try {
    const root = path.join(temporary, 'root'), native = path.join(root, 'dist/native');
    fs.mkdirSync(native, { recursive: true });
    for (const [key, source] of sources) {
      const destination = path.join(native, key);
      fs.cpSync(source, destination, { recursive: true, dereference: false });
      if (!contained(native, destination)) throw new Error('Staged target escapes native root: ' + key);
    }
    const distribution = assembleNativeDistribution(root, targets);
    for (const [key] of sources) {
      const [platform, arch] = key.split('-');
      if (!resolveNativeRuntime(root, { platform, arch, service: 'shell', command: 'cli', completeArtifact: true })) throw new Error('Aggregated target validation failed: ' + key);
    }
    const staged = path.join(native, 'distribution.json');
    if (hash(fs.readFileSync(staged)) !== hash(Buffer.from(JSON.stringify(distribution, null, 2) + '\n'))) throw new Error('Aggregated distribution bytes changed');
    if (fs.existsSync(output)) throw new Error('Native release output appeared during aggregation: ' + output);
    const sourceHashes = sources.map(([key, source]) => ({ target: key, path: source, sha256: hash(fs.readFileSync(path.join(native, key, key.startsWith('win32') ? 'aios-native.exe' : 'aios-native'))) }));
    fs.renameSync(native, output);
    return { event: 'native-release-aggregated', output, targets: distribution.requiredTargets, sourceHashes };
  } finally { fs.rmSync(temporary, { recursive: true, force: true }); }
}

try {
  console.log(JSON.stringify(run(options(process.argv.slice(2)))));
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
