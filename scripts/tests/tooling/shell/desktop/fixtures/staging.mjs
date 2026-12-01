import { createHash } from 'node:crypto';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';

export const digest = bytes => createHash('sha256').update(bytes).digest('hex');
export const nativeName = process.platform === 'win32' ? 'aios-native.exe' : 'aios-native';

export function fixtureRoot() {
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
  const dependency = path.join(native, 'icu', process.platform + '-' + process.arch);
  fs.mkdirSync(dependency, { recursive: true });
  const binary = Buffer.from('fixture native executable bytes');
  fs.writeFileSync(path.join(native, nativeName), binary, { mode: 0o755 });
  const files = {};
  for (const [key, name, content] of [['data', 'fixture-data.bin', 'native dependency'], ['license', 'LICENSE', 'fixture license']]) {
    fs.writeFileSync(path.join(dependency, name), content);
    files[key] = { name, sha256: digest(content) };
  }
  const manifest = JSON.stringify({ schemaVersion: 1, files }) + '\n';
  fs.writeFileSync(path.join(dependency, 'manifest.json'), manifest);
  fs.writeFileSync(path.join(native, 'capabilities.json'), JSON.stringify({
    schemaVersion: 1, runtime: 'aios-native', services: ['shell', 'memory'], commands: ['cli', 'memory'],
    binarySha256: digest(binary),
    nativeDependencies: { icu: { services: ['memory'], commands: ['cli'], manifest: 'icu/' + process.platform + '-' + process.arch + '/manifest.json', manifestSha256: digest(manifest) } },
  }) + '\n');
  return root;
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
  capabilities.nativeDependencies.dictionary = { services: ['memory'], commands: ['memory'], manifest: 'memory-only/manifest.json', manifestSha256: digest(fs.readFileSync(manifest)) };
  fs.writeFileSync(capabilitiesPath, JSON.stringify(capabilities));
  return { directory, payload, manifest, capabilitiesPath, capabilities };
}
