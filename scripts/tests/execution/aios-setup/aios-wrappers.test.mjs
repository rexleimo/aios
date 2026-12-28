import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { chmod, copyFile, mkdir, mkdtemp, readFile, readdir, writeFile } from 'node:fs/promises';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';

const repoRoot = process.cwd();
const bashWrapperTest = process.platform === 'win32' ? test.skip : test;
const powershellWrapperTest = process.platform === 'win32' ? test : test.skip;

async function createFakeNode(tempDir, captureFile) {
  const nodePath = path.join(tempDir, 'node');
  const script = `#!/usr/bin/env bash
set -euo pipefail
if [[ "\${1:-}" == "-p" ]]; then
  printf '24\n'
  exit 0
fi
printf '%s\n' "$@" > "$AIOS_CAPTURE_FILE"
exit 0
`;
  await writeFile(nodePath, script, 'utf8');
  await chmod(nodePath, 0o755);
  return nodePath;
}

async function runWrapper(scriptPath, args) {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'aios-wrapper-test-'));
  const captureFile = path.join(tempDir, 'capture.txt');
  await createFakeNode(tempDir, captureFile);
  const env = {
    ...process.env,
    PATH: `${tempDir}:${process.env.PATH}`,
    AIOS_CAPTURE_FILE: captureFile,
  };

  const result = spawnSync('bash', [scriptPath, ...args], {
    cwd: repoRoot,
    encoding: 'utf8',
    env,
  });

  const captured = await readFile(captureFile, 'utf8');
  return {
    result,
    captured: captured.split(/\r?\n/).filter(Boolean),
  };
}

async function runPowerShellWrapper(scriptName, args) {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'aios-ps-wrapper-test-'));
  const helperDir = path.join(tempDir, 'lib', 'environment', 'powershell');
  const captureFile = path.join(tempDir, 'capture.txt');

  await mkdir(helperDir, { recursive: true });
  await copyFile(
    path.join(repoRoot, 'scripts', scriptName),
    path.join(tempDir, scriptName)
  );
  await copyFile(
    path.join(repoRoot, 'scripts', 'lib', 'environment', 'powershell', 'aios-internal-wrapper.ps1'),
    path.join(helperDir, 'aios-internal-wrapper.ps1')
  );

  const fakeAios = `
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
Set-Content -LiteralPath $env:AIOS_CAPTURE_FILE -Value ($args -join "\`n") -Encoding utf8
exit 0
`;
  await writeFile(path.join(tempDir, 'aios.ps1'), fakeAios, 'utf8');

  const result = spawnSync('powershell', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-File', path.join(tempDir, scriptName), ...args], {
    cwd: repoRoot,
    encoding: 'utf8',
    env: {
      ...process.env,
      AIOS_CAPTURE_FILE: captureFile,
    },
  });

  const captured = (await readFile(captureFile, 'utf8')).replace(/^\uFEFF/u, '');
  return {
    result,
    captured: captured.split(/\r?\n/).filter(Boolean),
  };
}

async function runContextdbShellAiosFunction(args) {
  const tempDir = await mkdtemp(path.join(os.tmpdir(), 'aios-contextdb-shell-test-'));
  const scriptsDir = path.join(tempDir, 'scripts');
  const captureFile = path.join(tempDir, 'capture.txt');

  await mkdir(scriptsDir, { recursive: true });
  const fakeAios = `
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
Set-Content -LiteralPath $env:AIOS_CAPTURE_FILE -Value ($args -join "\`n") -Encoding utf8
exit 0
`;
  await writeFile(path.join(scriptsDir, 'aios.ps1'), fakeAios, 'utf8');

  const quotedArgs = args.map((arg) => `'${arg.replaceAll("'", "''")}'`).join(', ');
  const command = `
$env:AIOS_ROOT_DIR = '${tempDir.replaceAll("'", "''")}'
$env:AIOS_CAPTURE_FILE = '${captureFile.replaceAll("'", "''")}'
. '${path.join(repoRoot, 'scripts', 'contextdb-shell.ps1').replaceAll("'", "''")}'
$aiosArgs = @(${quotedArgs})
aios @aiosArgs
exit $global:LASTEXITCODE
`;

  const result = spawnSync('powershell', ['-NoProfile', '-ExecutionPolicy', 'Bypass', '-Command', command], {
    cwd: repoRoot,
    encoding: 'utf8',
    env: process.env,
  });

  const captured = (await readFile(captureFile, 'utf8')).replace(/^\uFEFF/u, '');
  return {
    result,
    captured: captured.split(/\r?\n/).filter(Boolean),
  };
}

bashWrapperTest('install-contextdb-shell.sh forwards explicit consent to internal shell install', async () => {
  const { result, captured } = await runWrapper('scripts/install-contextdb-shell.sh', ['--mode', 'repo-only', '--force', '--yes']);
  assert.equal(result.status, 0);
  assert.equal(captured[1], 'internal');
  assert.equal(captured[2], 'shell');
  assert.equal(captured[3], 'install');
  assert.deepEqual(captured.slice(4), ['--mode', 'repo-only', '--force', '--yes']);
});

bashWrapperTest('update-contextdb-skills.sh forwards to internal skills update', async () => {
  const { result, captured } = await runWrapper('scripts/update-contextdb-skills.sh', ['--client', 'gemini']);
  assert.equal(result.status, 0);
  assert.equal(captured[1], 'internal');
  assert.equal(captured[2], 'skills');
  assert.equal(captured[3], 'update');
  assert.deepEqual(captured.slice(4), ['--client', 'gemini']);
});

bashWrapperTest('doctor-browser-mcp.sh forwards help to internal browser doctor', async () => {
  const { result, captured } = await runWrapper('scripts/doctor-browser-mcp.sh', ['--help']);
  assert.equal(result.status, 0);
  assert.equal(captured[1], 'internal');
  assert.equal(captured[2], 'browser');
  assert.equal(captured[3], 'doctor');
  assert.deepEqual(captured.slice(4), ['--help']);
});

bashWrapperTest('start-browser-cdp.sh forwards to internal browser cdp-start', async () => {
  const { result, captured } = await runWrapper('scripts/start-browser-cdp.sh', ['--help']);
  assert.equal(result.status, 0);
  assert.equal(captured[1], 'internal');
  assert.equal(captured[2], 'browser');
  assert.equal(captured[3], 'cdp-start');
  assert.deepEqual(captured.slice(4), ['--help']);
});

test('install-contextdb-shell.ps1 is a thin wrapper', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'install-contextdb-shell.ps1'), 'utf8');
  assert.match(content, /Invoke-AiosInternalCommand/);
  assert.match(content, /-Target 'shell' -Action 'install'/);
});

powershellWrapperTest('install-contextdb-shell.ps1 normalizes PowerShell-style flags', async () => {
  const { result, captured } = await runPowerShellWrapper('install-contextdb-shell.ps1', ['-Mode', 'repo-only', '-Force']);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.deepEqual(captured, ['internal', 'shell', 'install', '--mode', 'repo-only', '--force']);
});

powershellWrapperTest('install-contextdb-shell.ps1 preserves canonical CLI-style flags', async () => {
  const { result, captured } = await runPowerShellWrapper('install-contextdb-shell.ps1', ['--mode', 'opt-in', '--force']);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.deepEqual(captured, ['internal', 'shell', 'install', '--mode', 'opt-in', '--force']);
});

powershellWrapperTest('update-contextdb-shell.ps1 normalizes rc-file and force flags', async () => {
  const profilePath = path.join(os.tmpdir(), 'aios-profile-smoke.ps1');
  const { result, captured } = await runPowerShellWrapper('update-contextdb-shell.ps1', ['-RcFile', profilePath, '-Force']);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.deepEqual(captured, ['internal', 'shell', 'update', '--rc-file', profilePath, '--force']);
});

powershellWrapperTest('install-privacy-guard.ps1 normalizes PowerShell-style flags', async () => {
  const { result, captured } = await runPowerShellWrapper('install-privacy-guard.ps1', ['-Enable', '-Mode', 'regex']);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.deepEqual(captured, ['internal', 'privacy', 'install', '--mode', 'regex', '--enable']);
});

powershellWrapperTest('contextdb PowerShell aios function preserves a single forwarded option', async () => {
  const { result, captured } = await runContextdbShellAiosFunction(['memo', '--help']);
  assert.equal(result.status, 0, result.stderr || result.stdout);
  assert.deepEqual(captured, ['memo', '--help']);
});

powershellWrapperTest('contextdb PowerShell aios function avoids raw Count under strict mode', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'contextdb-shell.ps1'), 'utf8');

  assert.match(content, /\$argList = @\(\$Args\)/u);
  assert.match(content, /\$restList = @\(\$rest\)/u);
  assert.doesNotMatch(content, /\$Args\.Count/u);
  assert.doesNotMatch(content, /\$rest\.Count/u);
});

test('contextdb PowerShell transparent wrappers preserve native stdout TTY', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'contextdb-shell.ps1'), 'utf8');

  assert.doesNotMatch(content, /\$global:LASTEXITCODE\s*=\s*Invoke-BridgeOrPassthrough/u);
  assert.doesNotMatch(content, /return\s+\(Invoke-NativeCommand/u);
  assert.doesNotMatch(content, /return\s+\$LASTEXITCODE/u);

  for (const name of ['codex', 'claude', 'gemini', 'opencode']) {
    assert.match(
      content,
      new RegExp(`function ${name} \\{[\\s\\S]*?\\n\\s+Invoke-BridgeOrPassthrough -Agent`, 'u')
    );
  }

  assert.match(content, /& node \$bridge "--agent" \$Agent "--command" \$Passthrough "--" @Arguments\r?\n\s+\$global:LASTEXITCODE = \$LASTEXITCODE/u);
});


test('contextdb zsh wrapper resolves bridge from AIOS_ROOT_DIR before ROOTPATH', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'contextdb-shell.zsh'), 'utf8');

  assert.match(content, /local rootpath="\$\{AIOS_ROOT_DIR:-\$\{AIOS_ROOT:-\$\{ROOTPATH:-\}\}\}"/u);
  assert.match(content, /\[warn\] AIOS_ROOT_DIR is not set/u);
});

test('contextdb PowerShell wrapper resolves bridge from AIOS_ROOT_DIR before ROOTPATH', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'contextdb-shell.ps1'), 'utf8');

  assert.match(content, /\$rootPath = if \(\$env:AIOS_ROOT_DIR\)/u);
  assert.match(content, /\[warn\] AIOS_ROOT_DIR is not set/u);
});

test('doctor-contextdb-skills.ps1 is a thin wrapper', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'doctor-contextdb-skills.ps1'), 'utf8');
  assert.match(content, /internal skills doctor/);
  assert.doesNotMatch(content, /\$ClientName:/);
});

test('status-browser-cdp.ps1 is a thin wrapper', async () => {
  const content = await readFile(path.join(repoRoot, 'scripts', 'status-browser-cdp.ps1'), 'utf8');
  assert.match(content, /internal browser cdp-status/);
});

// 中文注释：Windows PowerShell 5.1 在无 BOM 时按系统 ANSI 代码页（中文环境为 GBK 936）
// 解码 .ps1。中文注释的 UTF-8 字节数为奇数时，残留的首字节会吞掉紧随其后的换行，
// 导致整行被拼接、引号与花括号错位，最终报“表达式或语句中包含意外的标记”。
// 因此含非 ASCII 的 .ps1 必须带 UTF-8 BOM，与行尾风格无关。
test('PowerShell scripts with non-ASCII bytes carry a UTF-8 BOM', async () => {
  const scriptsDir = path.join(repoRoot, 'scripts');
  const entries = await readdir(scriptsDir, { withFileTypes: true });
  const ps1Files = entries.filter((entry) => entry.isFile() && entry.name.endsWith('.ps1'));
  assert.ok(ps1Files.length > 0, 'expected PowerShell scripts to audit');

  const offenders = [];
  for (const entry of ps1Files) {
    const bytes = await readFile(path.join(scriptsDir, entry.name));
    const hasNonAscii = bytes.some((byte) => byte >= 0x80);
    if (!hasNonAscii) continue;
    const hasBom = bytes.length >= 3 && bytes[0] === 0xef && bytes[1] === 0xbb && bytes[2] === 0xbf;
    if (!hasBom) offenders.push(`scripts/${entry.name}`);
  }

  assert.deepEqual(offenders, [], `non-ASCII .ps1 without UTF-8 BOM break Windows PowerShell 5.1 on GBK codepage: ${offenders.join(', ')}`);
});
