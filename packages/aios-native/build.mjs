import { spawnSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { cpSync, existsSync, mkdirSync, readFileSync, renameSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { prepareICU, inspectICU } from './cmd/prepare-icu/prepare.mjs';

const moduleRoot = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(moduleRoot, '..', '..');
const output = path.join(root, 'dist', 'native', process.platform + '-' + process.arch, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
const target = { GOOS: process.platform === 'win32' ? 'windows' : process.platform, GOARCH: ({ x64: 'amd64', ia32: '386' })[process.arch] || process.arch };

function run(args, command = 'go', quiet = false) {
  const result = spawnSync(command, args, { cwd: moduleRoot, encoding: 'utf8', windowsHide: true, timeout: 120_000 });
  if (result.error) throw result.error;
  if (!quiet && result.stdout) process.stdout.write(result.stdout);
  if (!quiet && result.stderr) process.stderr.write(result.stderr);
  if (result.status !== 0) process.exit(result.status || 1);
  return result.stdout || '';
}

// 中文注释：Go 的环境文件和进程覆盖都能改变目标；在准备依赖前检查真实生效值。
const effectiveTarget = JSON.parse(run(['env', '-json', 'GOOS', 'GOARCH']));
if (effectiveTarget.GOOS !== target.GOOS || effectiveTarget.GOARCH !== target.GOARCH) {
  throw new Error(`Native Go target mismatch: expected ${target.GOOS}/${target.GOARCH}; received ${effectiveTarget.GOOS}/${effectiveTarget.GOARCH}`);
}

// The release gate runs the hermetic tier: packages whose tests need the
// external completion-harness fixtures are listed explicitly and reported as
// unexecuted instead of silently skipping. Set AIOS_NATIVE_FULL_TIER=1 to run
// every package when the fixture hosts are mounted.
function goTestSelection() {
  const all = run(['list', './...'], 'go', true).split(/\r?\n/).filter(Boolean).sort();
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
// Canonical bundle location consumed by the Go tests (dist/native/icu/<target>);
// the built artifact also carries its own copy so the release closure stays
// self-contained relative to the binary.
const icuRoot = path.join(root, 'dist', 'native', 'icu');
const icuDirectory = await prepareICU({ outputDirectory: icuRoot });
const targetKey = process.platform + '-' + process.arch;
const artifactIcuDirectory = path.join(path.dirname(output), 'icu', targetKey);
if (!existsSync(artifactIcuDirectory)) {
  mkdirSync(path.dirname(artifactIcuDirectory), { recursive: true });
  cpSync(icuDirectory, artifactIcuDirectory, { recursive: true });
}
const icu = inspectICU(artifactIcuDirectory);
process.env.AIOS_ICU_LIBRARY_DIR ||= icuDirectory;

if (process.argv.includes('--check')) {
  run(['--test', 'cmd/prepare-icu/prepare.test.mjs'], process.execPath);
  const unformatted = run(['-l', 'cmd', 'internal'], 'gofmt');
  if (unformatted.trim()) throw new Error('Go source was not formatted; run gofmt and review the changes');
  run(['vet', './...']);
}
mkdirSync(path.dirname(output), { recursive: true });
run(['build', '-trimpath', '-ldflags=-s -w', '-o', output, './cmd/aios-native']);
// 中文注释：成功执行不证明架构相同（宿主可能启用了仿真），发布前再核验二进制构建信息。
const buildInformation = run(['version', '-m', output]);
const compiledTarget = Object.fromEntries([...buildInformation.matchAll(/^\s*build\s+(GOOS|GOARCH)=(\S+)\s*$/gm)].map(match => [match[1], match[2]]));
if (compiledTarget.GOOS !== target.GOOS || compiledTarget.GOARCH !== target.GOARCH) {
  throw new Error(`Native compiled Go target mismatch: expected ${target.GOOS}/${target.GOARCH}; received ${compiledTarget.GOOS}/${compiledTarget.GOARCH}`);
}
const capabilities = JSON.parse(run(['capabilities'], output));
if (capabilities?.schemaVersion !== 1 || capabilities.runtime !== 'aios-native' || !Array.isArray(capabilities.services)
  || !Array.isArray(capabilities.commands)
  || (capabilities.services.includes('auth') && !capabilities.commands.includes('cred'))) {
  throw new Error('Native runtime did not report its supported services');
}
const manifest = path.join(path.dirname(output), 'capabilities.json');
const temporary = `${manifest}.${process.pid}.tmp`;
writeFileSync(temporary, `${JSON.stringify({
  ...capabilities,
  platform: process.platform,
  arch: process.arch,
  binarySha256: createHash('sha256').update(readFileSync(output)).digest('hex'),
  nativeDependencies: {
    icu: {
      services: ['memory'], commands: ['cli', 'contextdb'],
      manifest: path.relative(path.dirname(output), path.join(artifactIcuDirectory, 'manifest.json')).split(path.sep).join('/'),
      manifestSha256: icu.manifestSha256,
    },
  },
}, null, 2)}\n`);
renameSync(temporary, manifest);
if (process.argv.includes('--check')) {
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
  const batch = 64;
  for (let index = 0; index < packages.length; index += batch) {
    run(['test', '-count=1', ...packages.slice(index, index + batch)]);
  }
}
console.log(JSON.stringify({ event: 'native-runtime-built', output, manifest, services: capabilities.services, compiledTarget }));
