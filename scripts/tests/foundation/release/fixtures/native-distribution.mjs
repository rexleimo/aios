import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';

export const sha256 = bytes => createHash('sha256').update(bytes).digest('hex');
export const targetKeys = ['darwin-arm64', 'linux-x64', 'win32-x64'];

export function inspectOrExtractZip(filename, destination) {
  const options = { encoding: 'utf8', windowsHide: true, timeout: 10000 };
  const result = spawnSync('unzip', destination ? ['-q', filename, '-d', destination] : ['-Z', '-l', filename], options);
  if (result.error?.code !== 'ENOENT') return result;
  const script = `import os,stat,sys,zipfile
with zipfile.ZipFile(sys.argv[1]) as archive:
 if len(sys.argv)>2:
  archive.extractall(sys.argv[2])
  for entry in archive.infolist():
   mode=(entry.external_attr>>16)&0o777
   if mode: os.chmod(os.path.join(sys.argv[2],entry.filename),mode)
 else:
  for entry in archive.infolist(): print(stat.filemode(entry.external_attr>>16),entry.filename)
`;
  const fallback = spawnSync('python3', ['-c', script, filename, ...(destination ? [destination] : [])], options);
  return { ...fallback, tool: 'Python stdlib zipfile (unzip absent: ENOENT)' };
}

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

/** Inject a CRC-only mutation into a fixture copy of the writer, after real Git archive. */
export function corruptArchiveWriter(source) {
  const needle = "    git(['archive', '--format=' + format, '--output=' + pending, tree]);";
  if (!source.includes(needle)) throw new Error('CRC fixture writer preimage mismatch');
  const injection = `
    if (format === 'zip') {
      const bytes = fs.readFileSync(pending);
      let offset = bytes.length - 22;
      while (offset >= Math.max(0, bytes.length - 65557) && bytes.readUInt32LE(offset) !== 0x02014b50) offset--;
      if (offset < 0) throw new Error('CRC fixture: no ZIP central directory');
      bytes[offset + 16] ^= 1;
      fs.writeFileSync(pending, bytes);
    }`;
  const modified = source.replace(needle, needle + injection);
  return { content: modified, sha256: sha256(Buffer.from(modified)) };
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
