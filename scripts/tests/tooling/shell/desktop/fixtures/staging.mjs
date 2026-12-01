import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const digest = bytes => createHash('sha256').update(bytes).digest('hex');
export const nativeName = process.platform === 'win32' ? 'aios-native.exe' : 'aios-native';

export function fixtureRoot({ targeted = false, targets = [] } = {}) {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'aios-stage-fixture-'));
  for (const relative of [
    'AGENTS.md', 'CHANGELOG.md', 'VERSION', '.nvmrc', '.node-version', '.npmrc',
    'MOTION.md', 'DESIGN.md', 'package.json', 'package-lock.json',
    'README.md', 'README-zh.md', 'skills-lock.json',
    'vendor', 'client-sources', 'agent-sources', 'skill-sources', 'rex-harness',
    'config', 'scripts', 'mcp-server', 'src', 'packages/debug-hub',
    'apps/shell/README.md', 'apps/shell/data', 'apps/shell/ui',
  ]) {
    const target = path.join(root, relative);
    fs.mkdirSync(path.dirname(target), { recursive: true });
    if (relative.includes('.')) fs.writeFileSync(target, relative + '\n');
    else fs.mkdirSync(target, { recursive: true });
  }
  fs.mkdirSync(path.join(root, 'apps/shell/ui/.next'), { recursive: true });
  fs.writeFileSync(path.join(root, 'apps/shell/ui/.next/BUILD_ID'), 'fixture');
  const native = path.join(root, 'dist/native');
  fs.mkdirSync(native, { recursive: true });
  if (targeted || targets.length > 0) {
    const keys = targets.length > 0 ? targets : [`${process.platform}-${process.arch}`];
    for (const key of keys) addTargetedArtifact(root, key);
  } else {
    const binary = Buffer.from('fixture native executable bytes');
    fs.writeFileSync(path.join(native, nativeName), binary, { mode: 0o755 });
    fs.writeFileSync(path.join(native, 'capabilities.json'), JSON.stringify({
      schemaVersion: 1, runtime: 'aios-native', services: ['shell', 'memory'], commands: ['cli', 'memory'],
      binarySha256: digest(binary),
    }) + '\n');
  }
  return root;
}

export function addTargetedArtifact(root, key) {
  const [platform, arch] = key.split('-');
  const dir = path.join(root, 'dist/native', key);
  fs.mkdirSync(dir, { recursive: true });
  const binName = platform === 'win32' ? 'aios-native.exe' : 'aios-native';
  const binary = Buffer.from(`fixture native executable bytes ${key}`);
  fs.writeFileSync(path.join(dir, binName), binary, { mode: 0o755 });
  fs.writeFileSync(path.join(dir, 'capabilities.json'), JSON.stringify({
    schemaVersion: 1, runtime: 'aios-native', platform, arch,
    services: ['shell', 'memory'], commands: ['cli', 'memory'],
    binarySha256: digest(binary),
  }) + '\n');
  return { dir, binary: path.join(dir, binName), binName, platform, arch, key };
}

export function addMemoryDependency(root) {
  const native = path.join(root, 'dist/native');
  const directory = path.join(native, 'memory-only');
  fs.mkdirSync(directory, { recursive: true });
  const payload = path.join(directory, 'dictionary.bin');
  fs.writeFileSync(payload, 'independent memory data');
  const manifest = path.join(directory, 'manifest.json');
  fs.writeFileSync(manifest, JSON.stringify({ schemaVersion: 1, files: { data: { name: 'dictionary.bin', sha256: digest(fs.readFileSync(payload)) } } }));
  const capabilitiesPath = path.join(native, 'capabilities.json');
  const capabilities = JSON.parse(fs.readFileSync(capabilitiesPath));
  capabilities.nativeDependencies ||= {};
  capabilities.nativeDependencies.dictionary = { services: ['memory'], commands: ['memory'], manifest: 'memory-only/manifest.json', manifestSha256: digest(fs.readFileSync(manifest)) };
  fs.writeFileSync(capabilitiesPath, JSON.stringify(capabilities));
  return { directory, payload, manifest, capabilitiesPath, capabilities };
}
