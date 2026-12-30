#!/usr/bin/env node
// Stage a self-contained capability tree for the AIOS Console package.
//
// The desktop installer must work with nothing else installed: one download, one
// shortcut, a working Console. That means it has to carry the three layers that
// currently live apart (see docs/adr/0007):
//   1. the capability tree (scripts/, config/, rex-harness/, skill sources, ...)
//   2. the built Console UI (apps/shell/ui/.next + its node_modules)
//   3. a Node runtime and the verified pure-Go native runtime
//
// The caller chooses the package destination. The staged tree is consumed by the
// native Console launcher. `npm run ui:setup` / `ui:build` are reused as the owners of the UI build —
// this script stages, it does not reimplement the build.
//
// Usage: node scripts/prepare-console-bundle.mjs [--root <dir>] [--node <path>] [--target <platform>-<arch>] [--platform <platform>] [--arch <arch>] [--json]
// Exit: 0 staged, 1 staging failed, 2 usage error.
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { resolveNativeRuntime } from './lib/foundation/platform/native-runtime.mjs';

const REPO = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const RUNTIME_REL = path.join('runtime');
const UI_REL = path.join('apps', 'shell', 'ui');

// Stage the self-contained desktop runtime with the built UI, Node and native artifacts.
const TREE = [
  'AGENTS.md', 'CHANGELOG.md', 'VERSION', '.nvmrc', '.node-version', '.npmrc',
  'MOTION.md', 'DESIGN.md',
  'package.json', 'package-lock.json',
  'README.md', 'README-zh.md', 'skills-lock.json',
  'vendor', 'client-sources', 'agent-sources', 'skill-sources', 'rex-harness',
  // mcp-server was retired from the canonical source tree. Keep the staging
  // manifest aligned with the source of truth instead of failing every bundle
  // build on a path that only exists in legacy installations.
  'config', 'scripts', 'src', 'packages/debug-hub',
  'apps/shell/README.md', 'apps/shell/data', UI_REL,
  'dist/native',
];

export function resolveBundleTarget({ target, platform, arch } = {}) {
  let resolvedPlatform = platform;
  let resolvedArch = arch;
  if (target !== undefined) {
    if (typeof target !== 'string' || !/^[a-z0-9]+-[a-z0-9]+$/u.test(target)) {
      throw new Error(`[bundle] invalid --target value: ${target}`);
    }
    const [targetPlatform, targetArch] = target.split('-');
    if (resolvedPlatform && resolvedPlatform !== targetPlatform) {
      throw new Error(`[bundle] conflicting --platform (${resolvedPlatform}) and --target (${target})`);
    }
    if (resolvedArch && resolvedArch !== targetArch) {
      throw new Error(`[bundle] conflicting --arch (${resolvedArch}) and --target (${target})`);
    }
    resolvedPlatform = targetPlatform;
    resolvedArch = targetArch;
  }
  resolvedPlatform ||= process.platform;
  resolvedArch ||= process.arch;
  if (!/^[a-z0-9]+$/u.test(resolvedPlatform) || !/^[a-z0-9]+$/u.test(resolvedArch)) {
    throw new Error(`[bundle] invalid target platform/arch: ${resolvedPlatform}-${resolvedArch}`);
  }
  return { platform: resolvedPlatform, arch: resolvedArch, key: `${resolvedPlatform}-${resolvedArch}` };
}

function parseArgs(argv) {
  const options = { root: REPO, node: process.execPath, json: false };
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (token === '--root' || token === '--node') {
      const value = argv[++i];
      if (!value) throw new Error(`[bundle] ${token} needs a value`);
      options[token.slice(2)] = path.resolve(value);
    } else if (token === '--target' || token === '--platform' || token === '--arch') {
      const value = argv[++i];
      if (!value) throw new Error(`[bundle] ${token} needs a value`);
      options[token.slice(2)] = value;
    } else if (token.startsWith('--target=')) {
      options.target = token.slice('--target='.length);
    } else if (token.startsWith('--platform=')) {
      options.platform = token.slice('--platform='.length);
    } else if (token.startsWith('--arch=')) {
      options.arch = token.slice('--arch='.length);
    } else if (token === '--json') options.json = true;
    else throw new Error(`[bundle] unknown option: ${token}`);
  }
  resolveBundleTarget(options);
  return options;
}

function run(command, args, cwd) {
  const result = spawnSync(command, args, { cwd, encoding: 'utf8', windowsHide: true });
  if (result.status !== 0) {
    throw new Error(`[bundle] ${command} ${args.join(' ')} failed (${result.status}): ${result.stderr || result.stdout}`);
  }
}

/** Build the Console once, through the same owner the developer workflow uses. */
export function buildUi(root, { node = process.execPath, runner = run } = {}) {
  runner(node, [path.join(root, 'scripts', 'aios-ui.mjs'), 'build', '--root', root], root);
}

/** Copy the release tree, excluding generated/ignored output we rebuild or never use. */
export function stageTree(root, dest, { fsImpl = fs, target, platform, arch } = {}) {
  const bundleTarget = resolveBundleTarget({ target, platform, arch });
  const runtimeQuery = {
    service: 'shell',
    command: 'cli',
    completeArtifact: true,
    platform: bundleTarget.platform,
    arch: bundleTarget.arch,
  };
  if (!resolveNativeRuntime(root, runtimeQuery)) {
    throw new Error(`[bundle] native runtime artifacts for ${bundleTarget.key} are missing or invalid; run npm run build:native before staging`);
  }
  // Source trees carry stale .next / node_modules from the developer's machine.
  // We rebuild both at staging time (buildUi) and copy the fresh output explicitly
  // in stageBuiltUi, so they are excluded here to avoid shipping a stale build.
  const excluded = new Set(['node_modules', '.git', '.next', 'tsconfig.tsbuildinfo', 'next-env.d.ts', '.aios', '__pycache__']);
  let files = 0;
  for (const rel of TREE) {
    const source = path.join(root, rel);
    if (!fsImpl.existsSync(source)) throw new Error(`[bundle] required path missing: ${rel}`);
    const targetPath = path.join(dest, rel);
    if (rel === 'dist/native') {
      const targetedSource = path.join(source, bundleTarget.key);
      if (fsImpl.existsSync(targetedSource) && fsImpl.statSync(targetedSource).isDirectory()) {
        fsImpl.mkdirSync(targetPath, { recursive: true });
        fsImpl.cpSync(targetedSource, path.join(targetPath, bundleTarget.key), {
          recursive: true,
          force: true,
          filter: (entry) => !excluded.has(path.basename(entry)),
        });
        const distributionPath = path.join(source, 'distribution.json');
        if (fsImpl.existsSync(distributionPath)) {
          fsImpl.copyFileSync(distributionPath, path.join(targetPath, 'distribution.json'));
        }
        files += 1;
        continue;
      }
    }
    fsImpl.mkdirSync(path.dirname(targetPath), { recursive: true });
    if (fsImpl.statSync(source).isDirectory()) {
      fsImpl.cpSync(source, targetPath, {
        recursive: true,
        force: true,
        filter: (entry) => !excluded.has(path.basename(entry)),
      });
      files += 1;
    } else {
      fsImpl.copyFileSync(source, targetPath);
      files += 1;
    }
  }
  if (!resolveNativeRuntime(dest, runtimeQuery)) {
    throw new Error(`[bundle] staged native runtime artifacts for ${bundleTarget.key} failed verification`);
  }
  return files;
}

/** Copy only the production UI output and dependencies into the staged tree. */
export function stageBuiltUi(root, dest, { fsImpl = fs, spawnImpl = spawnSync } = {}) {
  const sourceUi = path.join(root, UI_REL);
  const targetUi = path.join(dest, UI_REL);
  const buildId = path.join(sourceUi, '.next', 'BUILD_ID');
  if (!fsImpl.existsSync(buildId)) {
    throw new Error(`[bundle] UI build did not produce ${buildId}; run ui:build first`);
  }
  const nextBin = path.join(sourceUi, 'node_modules', 'next', 'dist', 'bin', 'next');
  if (!fsImpl.existsSync(nextBin)) {
    throw new Error(`[bundle] UI dependencies missing: ${nextBin}; run ui:setup first`);
  }
  fsImpl.cpSync(path.join(sourceUi, '.next'), path.join(targetUi, '.next'), {
    recursive: true,
    force: true,
    filter: (entry) => path.basename(entry) !== 'cache',
  });
  const standaloneServer = path.join(targetUi, '.next', 'standalone', 'server.js');
  if (fsImpl.existsSync(standaloneServer)) {
    const standaloneRoot = path.dirname(standaloneServer);
    fsImpl.mkdirSync(path.join(standaloneRoot, '.next'), { recursive: true });
    fsImpl.cpSync(path.join(targetUi, '.next', 'static'), path.join(standaloneRoot, '.next', 'static'), {
      recursive: true,
      force: true,
    });
    const publicDir = path.join(targetUi, 'public');
    if (fsImpl.existsSync(publicDir)) {
      fsImpl.cpSync(publicDir, path.join(standaloneRoot, 'public'), { recursive: true, force: true });
    }
    fsImpl.rmSync(path.join(targetUi, 'node_modules'), { recursive: true, force: true });
  } else {
    fsImpl.rmSync(path.join(targetUi, 'node_modules'), { recursive: true, force: true });
    const command = process.platform === 'win32' ? 'npm.cmd' : 'npm';
    const result = spawnImpl(command, ['ci', '--omit=dev', '--no-audit', '--no-fund'], {
      cwd: targetUi,
      encoding: 'utf8',
      windowsHide: true,
      shell: process.platform === 'win32',
    });
    if (result.status !== 0) {
      throw new Error(`[bundle] ${command} ci (UI production dependencies) failed (${result.status}): ${result.stderr || result.stdout}`);
    }
  }
  return path.relative(dest, path.join(targetUi, '.next', 'BUILD_ID'));
}

/**
 * Install the root package's production dependencies inside the staged tree.
 *
 * `commander`, `yaml` and friends are imported by `scripts/aios.mjs` and its
 * command modules. The source repo has them in node_modules, but the bundle
 * deliberately excludes generated output -- without this step the installed
 * exe reports ERR_MODULE_NOT_FOUND for every CLI-backed panel (mcp, memory,
 * workspaces, gateway). Installing from the staged lockfile keeps the bundle
 * reproducible instead of copying whatever a developer happened to have.
 */
export function stageRuntimeDependencies(dest, { spawnImpl = spawnSync } = {}) {
  const command = process.platform === 'win32' ? 'npm.cmd' : 'npm';
  const result = spawnImpl(command, ['ci', '--omit=dev', '--no-audit', '--no-fund'], {
    cwd: dest,
    encoding: 'utf8',
    windowsHide: true,
    shell: process.platform === 'win32',
  });
  if (result.status !== 0) {
    throw new Error(`[bundle] ${command} ci failed (${result.status}): ${result.stderr || result.stdout}`);
  }
  if (!fs.existsSync(path.join(dest, 'node_modules'))) {
    throw new Error('[bundle] npm ci reported success but produced no node_modules');
  }
  return 'node_modules';
}

/** Place the Node runtime inside the tree; aios-ui.mjs re-execs process.execPath. */
export function stageNode(dest, nodeBinary, { fsImpl = fs, platform = process.platform } = {}) {
  if (!fsImpl.existsSync(nodeBinary)) throw new Error(`[bundle] node runtime missing: ${nodeBinary}`);
  const binDir = path.join(dest, 'bin');
  fsImpl.mkdirSync(binDir, { recursive: true });
  const name = platform === 'win32' ? 'node.exe' : 'node';
  const target = path.join(binDir, name);
  fsImpl.copyFileSync(nodeBinary, target);
  if (platform !== 'win32') fsImpl.chmodSync(target, 0o755);
  return path.relative(dest, target);
}

export function stage({ root = REPO, node = process.execPath, target, platform, arch } = {}) {
  const bundleTarget = resolveBundleTarget({ target, platform, arch });
  const dest = path.join(root, RUNTIME_REL);
  fs.rmSync(dest, { recursive: true, force: true });
  fs.mkdirSync(dest, { recursive: true });
  buildUi(root, { node });
  const entries = stageTree(root, dest, { platform: bundleTarget.platform, arch: bundleTarget.arch });
  const depsRel = stageRuntimeDependencies(dest);
  const buildIdRel = stageBuiltUi(root, dest);
  const nodeRel = stageNode(dest, node, { platform: bundleTarget.platform });
  const manifest = {
    kind: 'aios.desktop-bundle.v1',
    target: bundleTarget.key,
    runtime: RUNTIME_REL.replace(/\\/g, '/'),
    entries,
    deps: depsRel,
    build: buildIdRel.replace(/\\/g, '/'),
    node: nodeRel.replace(/\\/g, '/'),
  };
  fs.writeFileSync(path.join(dest, 'bundle-manifest.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  return { dest, manifest };
}

if (process.argv[1] && fileURLToPath(import.meta.url) === path.resolve(process.argv[1])) {
  try {
    const options = parseArgs(process.argv.slice(2));
    const { dest, manifest } = stage(options);
    if (options.json) process.stdout.write(`${JSON.stringify(manifest, null, 2)}\n`);
    else process.stdout.write(`[bundle] staged ${manifest.entries} entries + node (${manifest.target}) -> ${dest}\n`);
  } catch (error) {
    process.stderr.write(`${error instanceof Error ? error.message : String(error)}\n`);
    process.exitCode = 1;
  }
}
