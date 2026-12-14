import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { mkdirSync, readFileSync, realpathSync, renameSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const moduleRoot = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(moduleRoot, '..', '..');

const SUPPORTED_TARGETS = {
  'win32-x64': { platform: 'win32', arch: 'x64', GOOS: 'windows', GOARCH: 'amd64', binaryName: 'aios-native.exe' },
  'linux-x64': { platform: 'linux', arch: 'x64', GOOS: 'linux', GOARCH: 'amd64', binaryName: 'aios-native' },
  'darwin-arm64': { platform: 'darwin', arch: 'arm64', GOOS: 'darwin', GOARCH: 'arm64', binaryName: 'aios-native' },
  'darwin-x64': { platform: 'darwin', arch: 'x64', GOOS: 'darwin', GOARCH: 'amd64', binaryName: 'aios-native' },
};

// Deterministic capabilities matching packages/aios-native/cmd/aios-native/commands.go,
// used when cross-compiling for a foreign target that cannot be executed on the host.
const DETERMINISTIC_CAPABILITIES = {
  schemaVersion: 1,
  runtime: 'aios-native',
  services: ['auth', 'browser', 'debug-hub', 'gateway', 'memory', 'shell'],
  commands: ['auth', 'browser', 'capabilities', 'cli', 'contextdb', 'cred', 'debug-hub', 'debug-hub-api', 'gateway', 'memory', 'rex-api', 'shell'],
};

function parseArgs(argv) {
  let check = false;
  let explicitTarget = null;
  for (let i = 0; i < argv.length; i += 1) {
    const token = argv[i];
    if (token === '--check') {
      check = true;
    } else if (token === '--target') {
      const value = argv[++i];
      if (!value) throw new Error('Missing value for --target (expected one of: ' + Object.keys(SUPPORTED_TARGETS).join(', ') + ')');
      explicitTarget = value;
    } else if (token.startsWith('--target=')) {
      explicitTarget = token.slice('--target='.length);
    } else {
      throw new Error(`Unknown option: ${token}`);
    }
  }
  if (explicitTarget !== null) {
    const resolved = SUPPORTED_TARGETS[explicitTarget];
    if (!resolved) {
      throw new Error(`Unsupported --target ${explicitTarget} (expected one of: ${Object.keys(SUPPORTED_TARGETS).join(', ')})`);
    }
    return { check, explicitTarget: true, target: resolved };
  }
  return {
    check,
    explicitTarget: false,
    target: {
      platform: process.platform,
      arch: process.arch,
      GOOS: process.platform === 'win32' ? 'windows' : process.platform,
      GOARCH: ({ x64: 'amd64', ia32: '386' })[process.arch] || process.arch,
      binaryName: process.platform === 'win32' ? 'aios-native.exe' : 'aios-native',
    },
  };
}

function run(args, command = 'go', { quiet = false, env, timeout = 120_000 } = {}) {
  const result = spawnSync(command, args, {
    cwd: moduleRoot,
    env: env ?? process.env,
    encoding: 'utf8',
    windowsHide: true,
    timeout,
  });
  if (result.error) throw result.error;
  if (!quiet && result.stdout) process.stdout.write(result.stdout);
  if (!quiet && result.stderr) process.stderr.write(result.stderr);
  if (result.status !== 0) process.exit(result.status || 1);
  return result.stdout || '';
}

const { check, explicitTarget, target } = parseArgs(process.argv.slice(2));
const isHostTarget = target.platform === process.platform && target.arch === process.arch;
const targetKey = `${target.platform}-${target.arch}`;
const output = path.join(root, 'dist', 'native', targetKey, target.binaryName);

// 中文注释：未显式指定 --target 时，Go 的环境文件和进程覆盖都能改变目标；构建前核验真实生效值。
if (!explicitTarget) {
  const effectiveTarget = JSON.parse(run(['env', '-json', 'GOOS', 'GOARCH'], 'go', { quiet: true }));
  if (effectiveTarget.GOOS !== target.GOOS || effectiveTarget.GOARCH !== target.GOARCH) {
    throw new Error(`Native Go target mismatch: expected ${target.GOOS}/${target.GOARCH}; received ${effectiveTarget.GOOS}/${effectiveTarget.GOARCH}`);
  }
}

const buildEnv = {
  ...process.env,
  GOOS: target.GOOS,
  GOARCH: target.GOARCH,
  CGO_ENABLED: '0',
};

// The release gate runs the hermetic tier: packages whose tests need the
// external completion-harness fixtures are listed explicitly and reported as
// unexecuted instead of silently skipping. Set AIOS_NATIVE_FULL_TIER=1 to run
// every package when the fixture hosts are mounted.
function goTestSelection() {
  const all = run(['list', './...'], 'go', { quiet: true, env: buildEnv }).split(/\r?\n/).filter(Boolean).sort();
  const listFile = path.join(moduleRoot, 'harness-only-packages.txt');
  const external = readFileSync(listFile, 'utf8').split(/\r?\n/)
    .map(line => line.trim()).filter(line => line && !line.startsWith('#'));
  const unknown = external.filter(pkg => !all.includes(pkg));
  if (unknown.length) throw new Error('harness-only-packages.txt lists unknown packages: ' + unknown.join(', '));
  const declared = new Set(external);
  const executed = all.filter(pkg => !declared.has(pkg));
  if (!executed.length) throw new Error('Harness-only test selection executed no packages');
  return { executed, unexecuted: [...declared].sort() };
}

if (check) {
  const unformatted = run(['-l', 'cmd', 'internal'], 'gofmt');
  if (unformatted.trim()) throw new Error('Go source was not formatted; run gofmt and review the changes');
  run(['vet', './...'], 'go', { env: buildEnv, timeout: 600_000 });
}

mkdirSync(path.dirname(output), { recursive: true });
run(['build', '-trimpath', '-ldflags=-s -w', '-o', output, './cmd/aios-native'], 'go', { env: buildEnv, timeout: 600_000 });

// 中文注释：成功执行不证明架构相同（宿主可能启用了仿真），发布前再核验二进制构建信息。
const buildInformation = run(['version', '-m', output], 'go', { quiet: true });
const compiledTarget = Object.fromEntries([...buildInformation.matchAll(/^\s*build\s+(GOOS|GOARCH)=(\S+)\s*$/gm)].map(match => [match[1], match[2]]));
if (compiledTarget.GOOS !== target.GOOS || compiledTarget.GOARCH !== target.GOARCH) {
  throw new Error(`Native compiled Go target mismatch: expected ${target.GOOS}/${target.GOARCH}; received ${compiledTarget.GOOS}/${compiledTarget.GOARCH}`);
}

const capabilities = isHostTarget
  ? JSON.parse(run(['capabilities'], output, { quiet: true }))
  : DETERMINISTIC_CAPABILITIES;

if (capabilities?.schemaVersion !== 1 || capabilities.runtime !== 'aios-native' || !Array.isArray(capabilities.services)
  || !Array.isArray(capabilities.commands)
  || (capabilities.services.includes('auth') && !capabilities.commands.includes('cred'))) {
  throw new Error('Native runtime did not report its supported services');
}

const manifest = path.join(path.dirname(output), 'capabilities.json');
const temporary = `${manifest}.${process.pid}.tmp`;
writeFileSync(temporary, `${JSON.stringify({
  ...capabilities,
  platform: target.platform,
  arch: target.arch,
  binarySha256: createHash('sha256').update(readFileSync(output)).digest('hex'),
}, null, 2)}\n`);
renameSync(temporary, manifest);

if (check && isHostTarget) {
  // Tests that assert against the actual main projection need the executable
  // that was just produced; the build-then-test order is deliberate.
  process.env.MEMO_STORAGE_BINARY = output;
  process.env.AIOS_RECOVERY_NATIVE_DIRECTORY = path.join(root, 'dist', 'native');
  const full = process.env.AIOS_NATIVE_FULL_TIER === '1';
  const selection = full ? null : goTestSelection();
  if (selection) {
    console.log(JSON.stringify({
      event: 'native-go-test-selection',
      tier: 'hermetic',
      executed: selection.executed.length,
      unexecuted: selection.unexecuted,
    }));
  } else {
    console.log(JSON.stringify({ event: 'native-go-test-selection', tier: 'full' }));
  }
  // Windows caps the verbatim command line at 32 KiB; run bounded batches so a
  // growing package list cannot fail the gate for an argument-length reason.
  const packages = selection ? selection.executed : ['./...'];
  // Darwin runners expose /var as an alias. Fixtures and child processes
  // both need the physical path reported by getcwd and runtime authentication.
  const testEnv = process.platform === 'darwin'
    ? { ...process.env, TMPDIR: realpathSync(tmpdir()) }
    : process.env;
  const batch = 64;
  for (let index = 0; index < packages.length; index += batch) {
    run(['test', '-count=1', ...packages.slice(index, index + batch)], 'go', { env: testEnv, timeout: 900_000 });
  }
}

console.log(JSON.stringify({
  event: 'native-runtime-built',
  target: targetKey,
  crossCompiled: !isHostTarget,
  output,
  manifest,
  services: capabilities.services,
  compiledTarget,
}));
