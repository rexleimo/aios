import { createHash } from 'node:crypto';
import { accessSync, chmodSync, constants, copyFileSync, lstatSync, mkdirSync, mkdtempSync, readFileSync, realpathSync, renameSync, rmSync, statSync, writeFileSync } from 'node:fs';
import path from 'node:path';

/* 中文注释：构建产物只有这一个选路 owner；未构建的旧安装保留原入口。 */
export function resolveNativeRuntime(rootDir, options = {}) {
  return inspectNativeRuntime(rootDir, options)?.binary ?? null;
}

function inspectNativeRuntime(rootDir, { service = 'shell', command, completeArtifact = false, platform = process.platform, arch = process.arch } = {}, bindDistribution = true) {
  if (typeof platform !== 'string' || typeof arch !== 'string' || !/^[a-z0-9]+$/u.test(platform) || !/^[a-z0-9]+$/u.test(arch)) return null;
  const nativeRoot = path.join(rootDir, 'dist', 'native');
  const key = platform + '-' + arch;
  const target = path.join(nativeRoot, key);
  try {
    const distributionPath = path.join(nativeRoot, 'distribution.json');
    const distributed = bindDistribution && pathPresent(distributionPath);
    const distribution = distributed ? readDistribution(distributionPath) : null;
    const targeted = pathPresent(target);
    // 中文注释：已声明的分发或已存在的目标失败时，禁止回落到可能属于其他平台的旧平铺文件。
    if (distributed && (!distribution.targets[key] || !targeted)) return null;
    const directory = targeted ? target : nativeRoot;
    const binary = path.join(directory, platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    if (!statSync(binary).isFile()) return null;
    accessSync(binary, platform === 'win32' ? constants.F_OK : constants.X_OK);
    const files = [binary];
    // 中文注释：发行包必须独立携带整份产物；普通选路仍只要求本次操作的依赖。
    if (completeArtifact && (!physicallyContained(rootDir, nativeRoot)
      || (targeted && !physicallyContained(nativeRoot, directory))
      || (distributed && !physicallyContained(nativeRoot, distributionPath))
      || !physicallyContained(directory, binary))) return null;
    if (targeted || completeArtifact || service !== 'shell' || command !== undefined) {
      // 中文注释：旧 Go 产物只实现 Shell。新增服务必须由与二进制哈希绑定的构建清单明确声明，
      // 不能把“存在一个可执行文件”误当成“这个版本已经迁移了所有服务”。
      const manifestPath = path.join(directory, 'capabilities.json');
      if (completeArtifact && !physicallyContained(directory, manifestPath)) return null;
      const rawManifest = readFileSync(manifestPath);
      if (distributed && createHash('sha256').update(rawManifest).digest('hex') !== distribution.targets[key].capabilitiesSha256) return null;
      const manifest = JSON.parse(rawManifest);
      if (manifest?.schemaVersion !== 1 || manifest.runtime !== 'aios-native'
        || (targeted && (manifest.platform !== platform || manifest.arch !== arch))
        || !Array.isArray(manifest.services) || !manifest.services.includes(service)
        || (command !== undefined && (!Array.isArray(manifest.commands) || !manifest.commands.includes(command)))
        || manifest.binarySha256 !== createHash('sha256').update(readFileSync(binary)).digest('hex')) return null;
      if (!declaredDependenciesAvailable(directory, manifest.nativeDependencies, { service, command, completeArtifact, files })) return null;
      files.push(manifestPath);
    }
    return { binary, files };
  } catch (error) {
    if (error instanceof SyntaxError) return null;
    if (['ENOENT', 'ENOTDIR', 'EACCES', 'EPERM', 'EISDIR', 'ELOOP'].includes(error?.code)) return null;
    if (completeArtifact && error?.code === 'EINVAL') return null;
    throw error;
  }
}

function pathPresent(filename) {
  try { lstatSync(filename); return true; }
  catch (error) { if (error.code === 'ENOENT') return false; throw error; }
}

function readDistribution(filename, raw = readFileSync(filename, 'utf8')) {
  const manifest = JSON.parse(raw);
  if (manifest?.schemaVersion !== 1 || manifest.runtime !== 'aios-native'
    || !manifest.targets || typeof manifest.targets !== 'object' || Array.isArray(manifest.targets)
    || Object.keys(manifest.targets).length === 0
    || !Array.isArray(manifest.requiredTargets) || manifest.requiredTargets.length === 0
    || new Set(manifest.requiredTargets).size !== manifest.requiredTargets.length) throw new SyntaxError('Invalid native distribution manifest');
  for (const [key, target] of Object.entries(manifest.targets)) {
    if (!target || typeof target.platform !== 'string' || typeof target.arch !== 'string'
      || !/^[a-z0-9]+$/u.test(target.platform) || !/^[a-z0-9]+$/u.test(target.arch)
      || key !== target.platform + '-' + target.arch
      || typeof target.capabilitiesSha256 !== 'string' || !/^[a-f0-9]{64}$/u.test(target.capabilitiesSha256)) throw new SyntaxError('Invalid native distribution target');
  }
  if (manifest.requiredTargets.some(key => typeof key !== 'string' || !Object.hasOwn(manifest.targets, key))) throw new SyntaxError('Native distribution required target is missing');
  return manifest;
}

function physicallyContained(directory, filename) {
  const relative = path.relative(realpathSync(directory), realpathSync(filename));
  return relative !== '' && relative !== '..' && !relative.startsWith(`..${path.sep}`) && !path.isAbsolute(relative);
}

function declaredDependenciesAvailable(directory, dependencies, { service, command, completeArtifact, files }) {
  if (dependencies === undefined) return true;
  if (!dependencies || typeof dependencies !== 'object' || Array.isArray(dependencies)) return false;
  for (const declaration of Object.values(dependencies)) {
    if (!declaration || !Array.isArray(declaration.services)) return false;
    if (!completeArtifact && !declaration.services.includes(service) && !(command !== undefined && Array.isArray(declaration.commands) && declaration.commands.includes(command))) continue;
    if (typeof declaration.manifest !== 'string' || path.isAbsolute(declaration.manifest)) return false;
    const filename = path.resolve(directory, declaration.manifest);
    const relative = path.relative(directory, filename);
    if (!relative || relative === '..' || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative)) return false;
    if (completeArtifact && !physicallyContained(directory, filename)) return false;
    if (!statSync(filename).isFile()) return false;
    const raw = readFileSync(filename);
    if (createHash('sha256').update(raw).digest('hex') !== declaration.manifestSha256) return false;
    const manifest = JSON.parse(raw);
    if (!manifest.files || typeof manifest.files !== 'object' || Array.isArray(manifest.files) || !Object.keys(manifest.files).length) return false;
    files.push(filename);
    for (const file of Object.values(manifest.files)) {
      if (!file || typeof file.name !== 'string' || !file.name || file.name === '.' || file.name === '..' || /[/\\:\0]/u.test(file.name)) return false;
      const payload = path.join(path.dirname(filename), file.name);
      if (completeArtifact && !physicallyContained(directory, payload)) return false;
      if (!lstatSync(payload).isFile() || createHash('sha256').update(readFileSync(payload)).digest('hex') !== file.sha256) return false;
      files.push(payload);
    }
  }
  return true;
}

function releaseArtifact(rootDir, key, bindDistribution = true) {
  const [platform, arch] = key.split('-');
  const artifact = inspectNativeRuntime(rootDir, { platform, arch, service: 'shell', command: 'cli', completeArtifact: true }, bindDistribution);
  const expected = path.join(rootDir, 'dist/native', key, platform === 'win32' ? 'aios-native.exe' : 'aios-native');
  if (!artifact || artifact.binary !== expected) throw new Error('Native release target unavailable: ' + key);
  return { ...artifact, platform, arch };
}

/** Declare only caller-selected targets after the existing owner verifies every dependency. */
export function assembleNativeDistribution(rootDir, requiredTargets) {
  if (!Array.isArray(requiredTargets) || !requiredTargets.length) throw new Error('At least one --target is required');
  if (new Set(requiredTargets).size !== requiredTargets.length || requiredTargets.some(key => typeof key !== 'string' || !/^[a-z0-9]+-[a-z0-9]+$/u.test(key))) throw new Error('Invalid native target declaration');
  const keys = [...requiredTargets].sort();
  // 中文注释：显式声明校验当前目标；被替换的旧分发不是重建产物的前置条件。
  const artifacts = keys.map(key => [key, releaseArtifact(rootDir, key, false)]);
  const document = { schemaVersion: 1, runtime: 'aios-native', requiredTargets: keys, targets: Object.fromEntries(artifacts.map(([key, artifact]) => [key, {
    platform: artifact.platform, arch: artifact.arch,
    capabilitiesSha256: createHash('sha256').update(readFileSync(path.join(path.dirname(artifact.binary), 'capabilities.json'))).digest('hex'),
  }])) };
  const filename = path.join(rootDir, 'dist/native/distribution.json');
  const temporary = mkdtempSync(path.join(path.dirname(filename), '.distribution-'));
  try {
    const staged = path.join(temporary, 'distribution.json');
    writeFileSync(staged, JSON.stringify(document, null, 2) + '\n', { flag: 'wx' });
    readDistribution(staged);
    renameSync(staged, filename);
  } finally { rmSync(temporary, { recursive: true, force: true }); }
  return document;
}

/** Validate the complete nonempty declaration through the same artifact owner used by selection. */
export function inspectNativeDistribution(rootDir) {
  const nativeRoot = path.resolve(rootDir, 'dist/native');
  const raw = readFileSync(path.join(nativeRoot, 'distribution.json'));
  const document = readDistribution(path.join(nativeRoot, 'distribution.json'), raw);
  const artifacts = Object.keys(document.targets).map(key => [key, releaseArtifact(rootDir, key)]);
  return { raw, document, artifacts };
}

/** Stage the verified closure, then revalidate its bytes before exposing a ready distribution. */
export function stageNativeDistribution(rootDir, destinationRoot) {
  const nativeRoot = path.resolve(rootDir, 'dist/native');
  const { raw, document, artifacts } = inspectNativeDistribution(rootDir);
  const destination = path.resolve(destinationRoot, 'dist/native');
  if (pathPresent(destination)) throw new Error('Native release destination already exists: ' + destination);
  mkdirSync(destinationRoot, { recursive: true });
  const destinationDist = path.dirname(destination);
  if (pathPresent(destinationDist) && (!statSync(destinationDist).isDirectory() || !physicallyContained(destinationRoot, destinationDist))) throw new Error('Native release destination escapes its root');
  mkdirSync(destinationDist, { recursive: true });
  const temporary = mkdtempSync(path.join(destinationDist, '.native-release-'));
  const stagedNative = path.join(temporary, 'dist/native');
  try {
    for (const [, artifact] of artifacts) for (const source of new Set(artifact.files)) {
      const relative = path.relative(nativeRoot, source);
      if (!relative || relative === '..' || relative.startsWith(`..${path.sep}`) || path.isAbsolute(relative) || !physicallyContained(nativeRoot, source)) throw new Error('Native release payload escapes its root');
      const staged = path.join(stagedNative, relative);
      mkdirSync(path.dirname(staged), { recursive: true });
      copyFileSync(source, staged);
      chmodSync(staged, statSync(source).mode);
    }
    writeFileSync(path.join(stagedNative, 'distribution.json'), raw, { flag: 'wx' });
    for (const [key] of artifacts) releaseArtifact(temporary, key);
    renameSync(stagedNative, destination);
  } finally { rmSync(temporary, { recursive: true, force: true }); }
  return { destination, targets: Object.keys(document.targets) };
}

export function resolveMemoryRuntime(rootDir, { nodeCommand = 'node' } = {}) {
  const binary = resolveNativeRuntime(rootDir, { service: 'memory' });
  return binary
    ? { command: binary, args: ['memory'] }
    : { command: nodeCommand, args: [path.join(rootDir, 'scripts', 'memory-mcp-server.mjs')] };
}

export function resolveBrowserRuntime(rootDir, { nodeCommand = 'node' } = {}) {
  const binary = resolveNativeRuntime(rootDir, { service: 'browser' });
  return binary
    ? { command: binary, args: ['browser'] }
    : { command: nodeCommand, args: [path.join(rootDir, 'scripts', 'run-local-browser-mcp.mjs')] };
}

export function resolveMemoCliRuntime(rootDir) {
  const binary = resolveNativeRuntime(rootDir, { service: 'memory', command: 'cli' });
  return binary ? { command: binary, args: ['cli', 'memo'] } : null;
}

export function resolveCliRuntime(rootDir, { platform = process.platform, arch = process.arch } = {}) {
  const binary = resolveNativeRuntime(rootDir, { service: 'shell', command: 'cli', platform, arch });
  return binary ? { binary, argsPrefix: ['cli'], target: `${platform}-${arch}` } : null;
}

export function resolveAuthRuntime(rootDir) {
  const binary = resolveNativeRuntime(rootDir, { service: 'auth', command: 'cred' });
  if (!binary) throw new Error('Native Auth runtime unavailable; build or update the native runtime.');
  return { command: binary, args: ['auth'] };
}

export function resolveContextDbRuntime(rootDir) {
  const binary = resolveNativeRuntime(rootDir, { service: 'shell', command: 'contextdb' });
  if (!binary) throw new Error('Native ContextDB runtime unavailable; build or update the native runtime.');
  return { command: binary, args: ['contextdb'] };
}

export function resolveGatewayRuntime(rootDir) {
  const binary = resolveNativeRuntime(rootDir, { service: 'gateway' });
  if (!binary) throw new Error('Native Gateway runtime unavailable; build or update the native runtime.');
  return { command: binary, args: ['gateway'] };
}
