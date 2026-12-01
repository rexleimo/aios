import assert from 'node:assert/strict';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { freshRoot } from '../fixtures/owned.mjs';
import { findRoot, sourceInputs, executable, sha256 } from './snapshot.mjs';
import { assertPublicBrowser } from '../public/command.mjs';
import { bindCurrentArtifact } from './artifact.mjs';

// Fixed positive check. No binary/phase/expected-exit knobs. Not run by design validation.
export async function runPublicChecker() {
  assert.equal(process.argv.length, 2, 'checker accepts no CLI arguments');
  if (!['win32', 'linux'].includes(process.platform)) {
    throw Object.assign(new Error('actual platform runner NOT RUN; Darwin crosscompile is separate'), { code: 'PLATFORM_NOT_RUN' });
  }
  const testRoot = path.dirname(path.dirname(fileURLToPath(import.meta.url)));
  const root = await findRoot(testRoot);
  const owned = await freshRoot();
  const report = { kind: 'browser.public-current-source-run.v1', caseID: 'BR-PUB-001', platform: process.platform, commands: [], status: 'BLOCKED' };
  let exitCode = 2;
  let inputFile, go, binary;
  const env = { ...process.env, GOTOOLCHAIN: 'local', CGO_ENABLED: '0', GOWORK: 'off', GOFLAGS: '-mod=readonly', GOPROXY: 'off', GOSUMDB: 'off',
    GOCACHE: path.join(owned.directory, 'go-cache'), GOTMPDIR: path.join(owned.directory, 'go-tmp'),
    TEMP: owned.directory, TMP: owned.directory, TMPDIR: owned.directory };
  await fs.mkdir(env.GOTMPDIR);
  async function command(program, argv, cwd, limit = 120000) {
    const child = await owned.spawn(program, argv, { cwd, env });
    let stdout = '', stderr = '', timedOut = false;
    child.stdin.end();
    const timer = setTimeout(() => { timedOut = true; }, limit);
    // Expiry is a blocker; cleanup identity-checks owned child rather than killing a tree by PID.
    let deadline;
    try {
      await Promise.race([child.browserTestClosed, new Promise((_, reject) => {
        deadline = setTimeout(() => reject(Object.assign(new Error('owned command deadline exceeded'), { code: 'FIXTURE_TIMEOUT' })), limit);
      })]);
    } finally {
      clearTimeout(timer); clearTimeout(deadline);
      stdout = Buffer.concat(child.browserTestCapture.stdout).toString('utf8');
      stderr = Buffer.concat(child.browserTestCapture.stderr).toString('utf8');
      report.commands.push({ program, argv, cwd, pid: child.pid, exitCode: child.exitCode, signal: child.signalCode, stdout, stderr, timedOut });
    }
    assert.equal(child.signalCode, null, 'tool was not signalled');
    assert.equal(child.exitCode, 0, `${program} infrastructure failed: ${stderr}`);
    return stdout;
  }
  try {
    report.before = await sourceInputs(root, testRoot);
    report.parentBuildBefore = bindCurrentArtifact(root);
    go = report.parentBuildBefore.sdk.path;
    env.GOROOT = report.parentBuildBefore.sdk.facts.GOROOT;
    env.GOOS = report.parentBuildBefore.sdk.facts.GOHOSTOS;
    env.GOARCH = report.parentBuildBefore.sdk.facts.GOHOSTARCH;
    report.goBefore = { path: go, sha256: sha256(await fs.readFile(go)) };
    report.toolchain = JSON.parse(await command(go, ['env', '-json', 'GOVERSION', 'GOOS', 'GOARCH', 'CGO_ENABLED', 'GOTOOLDIR', 'GOMODCACHE'], path.join(root, 'packages/aios-native')));
    report.policy = { GOTOOLCHAIN: 'local', CGO_ENABLED: '0', GOWORK: 'off', GOFLAGS: '-mod=readonly', GOPROXY: 'off', GOSUMDB: 'off', tempCachesOwned: true,
      sourceBuild: 'parent fresh Go1.25 production-closure proof verified; exact binary copied, no stale artifact or test-author root build' };
    binary = path.join(owned.directory, process.platform === 'win32' ? 'aios-native.exe' : 'aios-native');
    report.binary = binary;
    await fs.writeFile(binary, await fs.readFile(path.join(root, report.parentBuildBefore.binary.file)), { flag: 'wx', mode: 0o755 });
    report.binaryBefore = sha256(await fs.readFile(binary));
    assert.equal(report.binaryBefore, report.parentBuildBefore.binary.sha256);
    report.buildMetadata = await command(go, ['version', '-m', binary], root);
    const metadataVersion = report.buildMetadata.split(/\r?\n/)[0].match(/:\s+(go\S+)$/)?.[1];
    assert.equal(metadataVersion, report.toolchain.GOVERSION, 'binary runtime matches actual local compiler');
    const { inspectICU } = await import(pathToFileURL(path.join(root, 'packages/aios-native/cmd/prepare-icu/prepare.mjs')));
    const bundle = inspectICU(path.join(root, 'dist/native/icu', `${process.platform}-${process.arch}`));
    const runtimeDir = path.join(owned.directory, 'icu');
    await fs.mkdir(runtimeDir);
    report.runtimeBefore = [];
    for (const entry of [{ name: 'manifest.json' }, ...Object.values(bundle.files)]) {
      const source = path.join(bundle.directory, entry.name), target = path.join(runtimeDir, entry.name);
      const bytes = await fs.readFile(source);
      await fs.writeFile(target, bytes, { flag: 'wx' });
      report.runtimeBefore.push({ source, target, sha256: sha256(bytes) });
    }
    inspectICU(runtimeDir);
    env.AIOS_ICU_LIBRARY_DIR = runtimeDir;
    const capabilities = JSON.parse(await command(binary, ['capabilities'], owned.directory, 10000));
    report.capabilities = capabilities; // Diagnostic, not premature service-advertisement gate.
    const workspace = path.join(owned.directory, 'workspace');
    await fs.mkdir(path.join(workspace, 'config'), { recursive: true });
    inputFile = path.join(workspace, 'config/browser-profiles.json');
    await fs.writeFile(inputFile, '{"profiles":{}}\n');
    report.inputBefore = { file: inputFile, sha256: sha256(await fs.readFile(inputFile)) };
    const runtimeEnv = { ...env, AIOS_WORKSPACE_ROOT: workspace, AIOS_BROWSER_PROFILE_ROOT: path.join(owned.directory, 'profiles'),
      REXCIL_HOME: path.join(owned.directory, 'rexcil'), MCP_HTTP: '0', BROWSER_ACTION_PACING: '0' };
    for (const key of Object.keys(runtimeEnv)) if (key.toUpperCase() === 'PATH') delete runtimeEnv[key];
    runtimeEnv.PATH = path.join(owned.directory, 'no-node-on-path');
    await fs.mkdir(runtimeEnv.PATH);
    report.nativeNodeExcludedFromPATH = true;
    const context = { root, owned, binary, runtimeVersion: metadataVersion, workspace, env: runtimeEnv, testRoot };
    try {
      await assertPublicBrowser(context);
      report.status = 'PASS'; exitCode = 0;
    } catch (error) {
      report.status = ['FIXTURE_TIMEOUT', 'CLEANUP_BLOCKED'].includes(error.code) ? 'BLOCKED' : 'FAIL';
      exitCode = report.status === 'FAIL' ? 1 : 2;
      report.failure = { name: error.name, code: error.code, message: error.message };
    } finally { report.observation = context.observation; }
  } catch (error) {
    report.status = 'BLOCKED'; exitCode = 2;
    report.blocker = { code: error.code, message: error.message };
  } finally {
    try {
      report.after = await sourceInputs(root, testRoot);
      assert.deepEqual(report.after, report.before, 'input/module/test/runtime drift during run');
      report.parentBuildAfter = bindCurrentArtifact(root);
      assert.deepEqual(report.parentBuildAfter, report.parentBuildBefore, 'parent build/artifact drift during observation');
      if (inputFile) {
        report.inputAfter = { file: inputFile, sha256: sha256(await fs.readFile(inputFile)) };
        assert.deepEqual(report.inputAfter, report.inputBefore);
      }
      if (binary && report.binaryBefore) {
        report.binaryAfter = sha256(await fs.readFile(binary));
        assert.equal(report.binaryAfter, report.binaryBefore);
      }
      if (go && report.goBefore) {
        report.goAfter = { path: go, sha256: sha256(await fs.readFile(go)) };
        assert.deepEqual(report.goAfter, report.goBefore);
      }
      report.runtimeAfter = [];
      for (const entry of report.runtimeBefore ?? []) {
        const sourceHash = sha256(await fs.readFile(entry.source)), targetHash = sha256(await fs.readFile(entry.target));
        assert.equal(sourceHash, entry.sha256); assert.equal(targetHash, entry.sha256);
        report.runtimeAfter.push({ ...entry, sourceHash, targetHash });
      }
    } catch (error) {
      report.status = 'BLOCKED'; exitCode = 2;
      report.cleanupOrDrift = { code: error.code, message: error.message, detail: error.report };
    }
    try { report.cleanup = await owned.cleanup(); }
    catch (error) {
      report.status = 'BLOCKED'; exitCode = 2;
      report.cleanupOrDrift = { code: error.code, message: error.message, detail: error.report };
    }
    const recordDir = path.join(root, '.aios/planning/go-native');
    await fs.mkdir(recordDir, { recursive: true });
    const output = path.join(recordDir, `browser-native-test-public-run-${Date.now()}.json`);
    await fs.writeFile(output, JSON.stringify(report, null, 2) + '\n');
    console.log(JSON.stringify({ status: report.status, exitCode, caseID: report.caseID, output, cleanup: report.cleanup }));
    process.exitCode = exitCode;
  }
}

if (path.resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) await runPublicChecker();
