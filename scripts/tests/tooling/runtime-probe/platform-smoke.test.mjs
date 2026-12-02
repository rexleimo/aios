import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert';
import { describe, it } from 'node:test';

const rootDir = path.resolve(import.meta.dirname, '..', '..', '..', '..');

function readRepoSource(...segments) {
  return fs.readFileSync(path.join(rootDir, ...segments), 'utf8');
}

function countSourceLines(source) {
  const trimmed = String(source || '').trim();
  return trimmed ? trimmed.split(/\r?\n/u).length : 0;
}

describe('MCP Server Config - Local Runtime (static analysis)', () => {
  const browserFacadeSrc = readRepoSource('scripts', 'lib', 'tooling', 'components', 'browser', 'browser.mjs');
  const browserRuntimePathsSrc = readRepoSource('scripts', 'lib', 'tooling', 'components', 'browser', 'runtime', 'runtime-paths.mjs');
  const browserMcpBuilderSrc = readRepoSource('scripts', 'lib', 'tooling', 'components', 'browser', 'mcp', 'mcp-server-builders.mjs');
  const browserCdpServiceSrc = readRepoSource('scripts', 'lib', 'tooling', 'components', 'browser', 'runtime', 'cdp-service.mjs');
  const browserDoctorSrc = readRepoSource('scripts', 'lib', 'tooling', 'components', 'browser', 'lifecycle', 'doctor.mjs');

  it('browser component entrypoint stays a thin facade over focused modules', () => {
    assert.equal(countSourceLines(browserFacadeSrc) <= 40, true,
      'browser.mjs should stay a facade and keep browser responsibilities under components/browser/*');
    assert.ok(browserFacadeSrc.includes("from './mcp/mcp-config.mjs'"));
    assert.ok(browserFacadeSrc.includes("from './lifecycle/install.mjs'"));
    assert.ok(browserFacadeSrc.includes("from './runtime/cdp-service.mjs'"));
    assert.ok(browserFacadeSrc.includes("from './lifecycle/doctor.mjs'"));
  });

  it('preferred browser MCP always uses the repository-local Node launcher', () => {
    assert.ok(browserMcpBuilderSrc.includes('buildLocalBrowserMcpServer'));
    assert.ok(browserMcpBuilderSrc.includes('resolveLocalBrowserMcpScript'));
    assert.ok(!browserMcpBuilderSrc.includes('findBrowserUseRepo'));
    assert.ok(!browserMcpBuilderSrc.includes('resolveLauncherScript'));
    assert.ok(browserRuntimePathsSrc.includes('run-local-browser-mcp.mjs'));
  });

  it('local runtime keeps Python command only for auth-tools compatibility', () => {
    assert.ok(browserRuntimePathsSrc.includes("? 'python' : 'python3'"));
    assert.ok(!browserRuntimePathsSrc.includes('resolveVenvPythonPath'));
    assert.ok(!browserRuntimePathsSrc.includes('ai-browser-book'));
  });

  it('doctor checks the native browser binary and local launcher instead of an external checkout', () => {
    assert.ok(browserDoctorSrc.includes('nativeBrowserBinary'));
    assert.ok(browserDoctorSrc.includes('localBrowserMcpScript'));
    assert.ok(!browserDoctorSrc.includes('browserUseProjectDir'));
    assert.ok(!browserDoctorSrc.includes('browser-use bootstrap'));
  });

  it('resolveCdpServiceLayout has USERPROFILE fallback', () => {
    assert.ok(browserCdpServiceSrc.includes('process.env.USERPROFILE'),
      'resolveCdpServiceLayout should reference USERPROFILE');
  });
});

describe('Local Browser MCP Launcher Files', () => {
  it('repository-local launcher exists', () => {
    const localPath = path.join(rootDir, 'scripts', 'run-local-browser-mcp.mjs');
    assert.ok(fs.existsSync(localPath), `local launcher missing: ${localPath}`);
  });

  it('external browser-use launchers are removed', () => {
    assert.equal(fs.existsSync(path.join(rootDir, 'scripts', 'run-browser-use-mcp.sh')), false);
    assert.equal(fs.existsSync(path.join(rootDir, 'scripts', 'run-browser-use-mcp.ps1')), false);
    assert.equal(fs.existsSync(path.join(rootDir, 'scripts', 'browser-use-bootstrap.py')), false);
  });
});

describe('Browser Executable Paths — Multi-Platform (static analysis)', () => {
  const profilesSrc = fs.readFileSync(
    path.join(rootDir, 'packages', 'aios-native', 'internal', 'transport', 'browser', 'profiles.go'),
    'utf8',
  );

  it('macOS has Brave and Arc candidates', () => {
    const macSection = profilesSrc.slice(
      profilesSrc.indexOf('case "darwin":'),
      profilesSrc.indexOf('case "windows":'),
    );
    assert.ok(macSection.includes('Brave Browser'), 'missing Brave');
    assert.ok(macSection.includes('Arc.app'), 'missing Arc');
    assert.ok(macSection.includes('homebrew'), 'missing Homebrew path');
  });

  it('Windows has Brave and Chrome Canary', () => {
    const winSection = profilesSrc.slice(
      profilesSrc.indexOf('case "windows":'),
      profilesSrc.indexOf('default:', profilesSrc.indexOf('case "windows":')),
    );
    assert.ok(winSection.includes('BraveSoftware'), 'missing Brave');
    assert.ok(winSection.includes('Chrome SxS'), 'missing Chrome Canary');
  });

  it('Linux has Brave, Vivaldi, Flatpak', () => {
    const defaultStart = profilesSrc.indexOf('default:', profilesSrc.indexOf('case "windows":'));
    const linuxSection = profilesSrc.slice(defaultStart);
    assert.ok(linuxSection.includes('brave-browser'), 'missing Brave');
    assert.ok(linuxSection.includes('vivaldi'), 'missing Vivaldi');
    assert.ok(linuxSection.includes('flatpak'), 'missing Flatpak paths');
  });

  it('macOS browser candidates exist on current system', () => {
    const candidates = [
      '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome',
      '/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge',
      '/Applications/Chromium.app/Contents/MacOS/Chromium',
      '/opt/homebrew/bin/chromium',
      '/Applications/Brave Browser.app/Contents/MacOS/Brave Browser',
      '/Applications/Arc.app/Contents/MacOS/Arc',
    ];
    const found = candidates.filter((c) => fs.existsSync(c));
    console.log(`  macOS browser scan: ${found.length}/${candidates.length} found`);
    if (found.length > 0) {
      console.log(`  Paths: ${found.join(', ')}`);
    } else {
      console.log('  No system browsers found (will use Playwright bundled chromium)');
    }
    // Not an assertion — just informational
    assert.ok(true);
  });
});

describe('REQUIRED: py/py3 — Cross-Platform Safety', () => {
  it('aios-cred.mjs stays a platform-safe native Auth frontend without backend fallback', () => {
    const content = fs.readFileSync(path.join(rootDir, 'scripts', 'aios-cred.mjs'), 'utf8');
    // ADR0015 / Auth A14+B17 supersede the Python backend. Actual five-verb
    // forwarding is exercised by the separate installation/runtime acceptance.
    assert.match(content, /fileURLToPath\(new URL\('\.\.\/', import\.meta\.url\)\)/u, 'decode the platform path before native selection');
    assert.match(content, /resolveAuthRuntime\(root\)/u, 'use the canonical Auth artifact selector');
    assert.match(content, /spawn\(runtime\.command,\s*\['cred',\s*\.\.\.process\.argv\.slice\(2\)\]/u, 'forward every credential verb and literal argument');
    assert.match(content, /stdio:\s*'inherit',\s*windowsHide:\s*true/u, 'preserve streams and hide Windows child windows');
    assert.match(content, /process\.exitCode = code \?\? 1/u, 'propagate native failure status');
    assert.doesNotMatch(content, /\b(?:resolvePython|python3?|credentials\.py|spawnSync)\b|shell:\s*true/u, 'no Python/backend fallback or shell argument interpretation');
  });

  it('self-update.mjs uses USERPROFILE fallback', () => {
    const content = fs.readFileSync(path.join(rootDir, 'scripts', 'lib', 'execution', 'lifecycle', 'setup', 'self-update.mjs'), 'utf8');
    assert.ok(content.includes('USERPROFILE'), 'should reference USERPROFILE');
  });

  it('self-update.mjs enables TLS 1.2 before Windows release installer request', () => {
    const content = fs.readFileSync(path.join(rootDir, 'scripts', 'lib', 'execution', 'lifecycle', 'setup', 'self-update.mjs'), 'utf8');
    // The installer command (preferred local path, remote `irm` fetch as
    // fallback) is composed into one PowerShell script. The security contract
    // is that the TLS assignment is the FIRST statement of that script, so it
    // holds for both installer paths. Raw-text ordering cannot express this:
    // the `irm` URL is defined earlier as the fallback branch of installerCmd.
    assert.match(
      content,
      /const script = \[\s*'\[Net\.ServicePointManager\]::SecurityProtocol = \[Net\.SecurityProtocolType\]::Tls12'/u,
      'the generated PowerShell script must set TLS 1.2 as its first statement',
    );
    assert.ok(
      /irm "\$\{installerAssetBase\}\/aios-install\.ps1"/.test(content),
      'should keep the remote installer fetch as fallback',
    );
  });

  it('dispatch starts TUI through local tsx cli instead of npx shell', () => {
    // TUI startup moved out of dispatch.mjs into dispatch/helpers.mjs when the
    // 425-line barrel was split; assert against the module that owns the launch.
    const content = fs.readFileSync(path.join(rootDir, 'scripts', 'lib', 'tooling', 'cli', 'dispatch', 'helpers.mjs'), 'utf8');
    assert.ok(content.includes("node_modules', 'tsx', 'dist', 'cli.mjs'"), 'should resolve local tsx cli');
    assert.ok(content.includes('spawnSync(process.execPath'), 'should launch local tsx with node');
    assert.ok(!content.includes('npx tsx'), 'should not depend on npx for TUI startup');
  });
});

describe('Shell Script Parity — MCP & ContextDB (static analysis)', () => {
  it('contextdb genealogy server has cross-platform browser open', () => {
    const otherContent = fs.readFileSync(
      path.join(rootDir, 'packages', 'aios-native', 'internal', 'contextdb', 'galaxy', 'open_other.go'),
      'utf8',
    );
    const winContent = fs.readFileSync(
      path.join(rootDir, 'packages', 'aios-native', 'internal', 'contextdb', 'galaxy', 'open_windows.go'),
      'utf8',
    );
    assert.ok(otherContent.includes('runtime.GOOS == "darwin"'), 'should check darwin');
    assert.ok(otherContent.includes('xdg-open'), 'should have Linux fallback');
    assert.ok(winContent.includes('HideWindow: true'), 'should hide Windows cmd window');
  });

  it('shell.mjs buildPowerShellBlock exists alongside buildPosixBlock', () => {
    const content = fs.readFileSync(path.join(rootDir, 'scripts', 'lib', 'tooling', 'components', 'shell.mjs'), 'utf8');
    assert.ok(content.includes('buildPowerShellBlock'), 'should have PS block builder');
    assert.ok(content.includes('buildPosixBlock'), 'should have POSIX block builder');
  });
});

describe('Existing CI Smoke — Windows', () => {
  it('windows-shell-smoke.yml workflow exists', () => {
    const ciPath = path.join(rootDir, '.github', 'workflows', 'windows-shell-smoke.yml');
    assert.ok(fs.existsSync(ciPath), 'Windows CI workflow missing');
  });

  it('workflow tests shell install/uninstall on windows-latest', () => {
    const content = fs.readFileSync(
      path.join(rootDir, '.github', 'workflows', 'windows-shell-smoke.yml'), 'utf8'
    );
    assert.ok(content.includes('windows-latest'), 'should run on windows-latest');
    assert.ok(content.includes('install-contextdb-shell.ps1'), 'should test shell install');
    assert.ok(content.includes('uninstall-contextdb-shell.ps1'), 'should test shell uninstall');
  });
});
