import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

export const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
export const targetKeys = ['darwin-arm64', 'linux-x64', 'win32-x64'];

export function writeFile(root, relative, value, options) {
  const filename = path.join(root, relative);
  fs.mkdirSync(path.dirname(filename), { recursive: true });
  fs.writeFileSync(filename, value, options);
  return filename;
}

export function seedNativeArtifacts(root, keys = targetKeys, { withDependency = false } = {}) {
  writeFile(root, 'packages/aios-native/go.mod', 'module fixture/aios-native\n\ngo 1.25.0\n');
  writeFile(root, 'packages/aios-native/go.sum', '// fixture module sums\n');
  writeFile(root, 'packages/aios-native/build.mjs', '// fixture Go source payload; never executed\n');
  writeFile(root, 'packages/aios-native/cmd/aios-native/main.go', 'package main\nfunc main() {}\n');
  const targets = keys.map(key => {
    const [platform, arch] = key.split('-');
    const directory = path.join(root, 'dist/native', key);
    const binary = writeFile(directory, platform === 'win32' ? 'aios-native.exe' : 'aios-native', 'fixture executable ' + key, { mode: 0o755 });
    const capabilities = {
      schemaVersion: 1, runtime: 'aios-native', platform, arch, services: ['shell', 'memory'], commands: ['cli'],
      binarySha256: sha256(fs.readFileSync(binary)),
    };
    let payload = null;
    let dependencyPath = null;
    if (withDependency) {
      payload = writeFile(directory, 'assets/library.bin', 'fixture dependency ' + key);
      const dependency = { files: { common: { name: 'library.bin', sha256: sha256(fs.readFileSync(payload)) } } };
      dependencyPath = writeFile(directory, 'assets/manifest.json', JSON.stringify(dependency));
      capabilities.nativeDependencies = {
        assets: { services: ['memory'], manifest: 'assets/manifest.json', manifestSha256: sha256(fs.readFileSync(dependencyPath)) },
      };
    }
    const capabilityPath = writeFile(directory, 'capabilities.json', JSON.stringify(capabilities));
    return { key, platform, arch, directory, binary, payload, dependencyPath, capabilityPath, capabilities };
  });
  return targets;
}

export function declareFixtureDistribution(root, targets) {
  return writeFile(root, 'dist/native/distribution.json', JSON.stringify({
    schemaVersion: 1, runtime: 'aios-native', requiredTargets: targets.map(target => target.key),
    targets: Object.fromEntries(targets.map(target => [target.key, { platform: target.platform, arch: target.arch, capabilitiesSha256: sha256(fs.readFileSync(target.capabilityPath)) }])),
  }));
}

export function copyReleaseOwner(root) {
  const owner = 'scripts/lib/foundation/platform/native-runtime.mjs';
  writeFile(root, owner, fs.readFileSync(path.resolve(owner)));
  const entry = 'scripts/prepare-native-release.mjs';
  if (fs.existsSync(entry)) writeFile(root, entry, fs.readFileSync(entry));
  const archive = 'scripts/lib/execution/lifecycle/release/release-archive.mjs';
  if (fs.existsSync(archive)) writeFile(root, archive, fs.readFileSync(archive));
  const assembler = 'scripts/assemble-native-release.mjs';
  if (fs.existsSync(assembler)) writeFile(root, assembler, fs.readFileSync(assembler));
}
