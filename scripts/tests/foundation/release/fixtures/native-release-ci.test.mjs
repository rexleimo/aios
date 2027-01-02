import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { parse as parseYaml } from 'yaml';
import { resolveNativeRuntime } from '../../../../lib/foundation/platform/native-runtime.mjs';
import { copyReleaseOwner, declareFixtureDistribution, seedNativeArtifacts, sha256, writeFile } from './native-distribution.mjs';

function fixture(t){const directory=fs.mkdtempSync(path.join(os.tmpdir(),'aios-native-ci-'));t.after(()=>fs.rmSync(directory,{recursive:true,force:true}));copyReleaseOwner(directory);return directory;}
function seedArtifact(t,root,key,options){const source=fixture(t);seedNativeArtifacts(source,[key],options);const destination=path.join(root,'artifacts/native-'+key,key);fs.cpSync(path.join(source,'dist/native',key),destination,{recursive:true});return destination;}
function assemble(root,keys,output=path.join(root,'dist/native')){return spawnSync(process.execPath,[path.join(root,'scripts/assemble-native-release.mjs'),'--artifacts',path.join(root,'artifacts'),'--output',output,...keys.flatMap(key=>['--target',key])],{cwd:root,encoding:'utf8',windowsHide:true,timeout:15000});}
const manifestPath=root=>path.join(root,'dist/native/distribution.json');
const readManifest=root=>JSON.parse(fs.readFileSync(manifestPath(root)));
const releaseTargets=['darwin-arm64','darwin-x64','linux-x64','win32-x64'];

test('release assembler preserves all four target directories and declares exact inventory', t => {
  const root = fixture(t);
  for (const key of releaseTargets) seedArtifact(t, root, key);
  const result = assemble(root, [...releaseTargets].reverse());
  assert.equal(result.status, 0, result.stderr);
  const document = readManifest(root);
  assert.deepEqual(document.requiredTargets, releaseTargets);
  assert.deepEqual(Object.keys(document.targets), releaseTargets);
  for (const key of releaseTargets) {
    const [platform, arch] = key.split('-');
    assert.equal(typeof resolveNativeRuntime(root, { platform, arch, completeArtifact: true }), 'string');
  }
});

for (const problem of ['missing target', 'duplicate target', 'flattened artifact', 'corrupt dependency']) {
  test('release assembler refuses ' + problem + ' without partial output', t => {
    const root = fixture(t), keys = problem === 'missing target' ? releaseTargets.slice(0, 3) : releaseTargets;
    for (const key of keys) seedArtifact(t, root, key, { withDependency: problem === 'corrupt dependency' });
    if (problem === 'duplicate target') {
      const source = path.join(root, 'artifacts/native-linux-x64/linux-x64');
      fs.cpSync(source, path.join(root, 'artifacts/duplicate/linux-x64'), { recursive: true });
    }
    if (problem === 'flattened artifact') {
      fs.cpSync(path.join(root, 'artifacts/native-linux-x64/linux-x64'), path.join(root, 'artifacts/flat'), { recursive: true });
      fs.rmSync(path.join(root, 'artifacts/native-linux-x64'), { recursive: true });
    }
    if (problem === 'corrupt dependency') fs.appendFileSync(path.join(root, 'artifacts/native-linux-x64/linux-x64/assets/library.bin'), 'bad');
    const result = assemble(root, releaseTargets);
    assert.notEqual(result.status, 0, problem + ' must fail');
    assert.match(result.stderr, problem === 'duplicate target' ? /duplicate/iu : problem === 'corrupt dependency' ? /dependency|unavailable/iu : /missing|target directory|flatten/iu);
    assert.equal(fs.existsSync(manifestPath(root)), false);
  });
}

test('release workflow builds and explicitly assembles the approved four-target inventory', () => {
  const workflow = parseYaml(fs.readFileSync(path.resolve('.github/workflows/release.yml'), 'utf8'));
  const native = workflow.jobs['native-build'];
  assert.ok(native, 'native-build job is required');
  assert.deepEqual(native.strategy.matrix.include.map(row => row.target).sort(), releaseTargets);
  assert.ok(workflow.jobs.build.needs.includes('native-build'));
  const steps = workflow.jobs.build.steps;
  const assembleIndex = steps.findIndex(step => String(step.run || '').includes('scripts/assemble-native-release.mjs'));
  const releaseIndex = steps.findIndex(step => String(step.run || '').includes('gh release create'));
  assert.ok(assembleIndex >= 0 && releaseIndex > assembleIndex, 'native assembly must precede the stable Release creation');
  const workflowText = fs.readFileSync(path.resolve('.github/workflows/release.yml'), 'utf8');
  assert.doesNotMatch(workflowText, /aios-install\.(?:sh|ps1)|aios\.(?:tar\.gz|zip)|scripts\/package-release\.(?:sh|ps1)/u,
    'stable release must not publish retired script or archive assets');
  const assembleRun = String(steps[assembleIndex].run || '');
  for (const key of releaseTargets) assert.ok(assembleRun.includes('--target ' + key), 'missing explicit target ' + key);
  assert.ok(steps.some(step => String(step.uses || '').includes('actions/download-artifact')));
});

test('release workflow uses supported macOS runners', () => {
  const workflow = parseYaml(fs.readFileSync(path.resolve('.github/workflows/release.yml'), 'utf8'));
  const rows = workflow.jobs['native-build'].strategy.matrix.include;
  const runners = Object.fromEntries(rows.map(row => [row.target, row.runner]));
  assert.equal(runners['darwin-x64'], 'macos-15-intel');
  assert.equal(runners['darwin-arm64'], 'macos-15-intel');
  assert.ok(rows.every(row => !['macos-13', 'macos-14'].includes(row.runner)));
});

test('desktop Console macOS packages carry the branded icon and a sealed app bundle', () => {
  const workflowPath = path.resolve('.github/workflows/desktop-console-release.yml');
  const workflowText = fs.readFileSync(workflowPath, 'utf8');
  const workflow = parseYaml(workflowText);
  const build = workflow.jobs.build;
  const launcherStep = build.steps.find(step => step.name === 'Build native Console launcher');
  const packageStep = build.steps.find(step => step.name === 'Build macOS package');
  const verifyStep = build.steps.find(step => step.name === 'Verify macOS package contents');
  assert.ok(launcherStep, 'native launcher step is required');
  assert.ok(packageStep, 'macOS package step is required');
  assert.ok(verifyStep, 'macOS package verification step is required');
  const packageRun = String(packageStep.run);
  const launcherRun = String(launcherStep.run);
  const verifyRun = String(verifyStep.run);
  assert.match(packageRun, /apps\/shell\/ui\/public\/aios-mark\.png/u);
  assert.match(packageRun, /AIOSWebView/u);
  assert.match(launcherRun, /swiftc .*framework Cocoa .*framework WebKit/u);
  assert.match(packageRun, /tiff2icns/u);
  assert.match(packageRun, /CFBundleIconFile.*AIOS/u);
  assert.match(packageRun, /CFBundleIconName.*AIOS/u);
  assert.match(packageRun, /LSUIElement.*true/u);
  assert.match(packageRun, /find .*Contents\/Resources\/runtime.*-type l -delete/u);
  assert.match(packageRun, /APPLE_DEVELOPER_IDENTITY/u);
  assert.match(packageRun, /codesign --force --deep --options runtime --timestamp/u);
  assert.match(packageRun, /--sign "\$APPLE_DEVELOPER_IDENTITY"/u);
  assert.match(packageRun, /codesign --verify --deep --strict/u);
  assert.match(packageRun, /xcrun notarytool submit/u);
  assert.match(packageRun, /xcrun stapler staple/u);
  assert.match(packageRun, /xcrun stapler validate/u);
  assert.match(verifyRun, /Contents\/Resources\/AIOS\.icns/u);
  assert.match(verifyRun, /Contents\/MacOS\/AIOSWebView/u);
  assert.match(verifyRun, /PlistBuddy.*CFBundleIconFile/u);
  assert.match(verifyRun, /codesign --verify --deep --strict/u);
  assert.match(verifyRun, /ditto/u);
  assert.match(verifyRun, /AIOS-installed\.app/u);
  assert.match(verifyRun, /Contents\/MacOS\/AIOS/u);
  assert.match(verifyRun, /curl --fail/u);
  assert.match(verifyRun, /--cookie-jar/u);
});

test('release workflow explicitly declares every native target before universal packaging', () => {
  const workflow = parseYaml(fs.readFileSync(path.resolve('.github/workflows/release.yml'), 'utf8'));
  const steps = workflow.jobs.build.steps;
  const assembleIndex = steps.findIndex(step => String(step.run || '').includes('scripts/assemble-native-release.mjs'));
  const declareIndex = steps.findIndex(step => String(step.run || '').includes('scripts/prepare-native-release.mjs'));
  const releaseIndex = steps.findIndex(step => String(step.run || '').includes('gh release create'));
  assert.ok(assembleIndex >= 0 && declareIndex > assembleIndex && releaseIndex > declareIndex, 'canonical target declaration must follow aggregation and precede stable Release creation');
  const declareRun = String(steps[declareIndex].run || '');
  for (const key of releaseTargets) assert.ok(declareRun.includes('--target ' + key), 'missing canonical target declaration ' + key);
});

test('release assembler rejects nested descendant escapes', t => {
  const root = fixture(t);
  for (const key of releaseTargets) seedArtifact(t, root, key);
  const outside = path.dirname(writeFile(root, 'outside/sentinel.txt', 'escape'));
  fs.symlinkSync(outside, path.join(root, 'artifacts/native-linux-x64/linux-x64/escape'),
    process.platform === 'win32' ? 'junction' : 'dir');
  const result = assemble(root, releaseTargets);
  assert.notEqual(result.status, 0);
  assert.match(result.stderr, /escape|Unsupported/iu);
  assert.equal(fs.existsSync(manifestPath(root)), false);
});

test('release workflow preserves modes and independently checks both compiled target fields', () => {
  const workflow = parseYaml(fs.readFileSync(path.resolve('.github/workflows/release.yml'), 'utf8'));
  const native = workflow.jobs['native-build'];
  const validation = String(native.steps.find(step => step.name === 'Validate and build native target').run);
  assert.match(validation, /GOOS=\$EXPECTED_GOOS/u);
  assert.match(validation, /GOARCH=\$EXPECTED_GOARCH/u);
  assert.match(validation, /tar -czf/);
  const upload = native.steps.find(step => String(step.uses || '').includes('actions/upload-artifact'));
  assert.match(String(upload.with.path), /\.tar\.gz$/u);
  const buildSteps = workflow.jobs.build.steps.map(step => String(step.run || ''));
  assert.ok(buildSteps.some(step => step.includes('tar -xzf')));
  assert.ok(buildSteps.some(step => step.includes('native-artifacts-extracted')));
  const steps = workflow.jobs.build.steps;
  const download = steps.find(step => step.with?.pattern === 'native-*');
  const extract = steps.find(step => step.run?.includes('tar -xzf'));
  assert.equal(download.with.path, '${{ runner.temp }}/native-artifacts');
  assert.equal(extract['working-directory'], '${{ runner.temp }}');
  assert.ok(buildSteps.some(step => step.includes('--artifacts "$RUNNER_TEMP/native-artifacts-extracted"')));
});


test('CI script tests build the host Go runtime before invoking native-backed suites', () => {
  const workflow = parseYaml(fs.readFileSync(path.resolve('.github/workflows/ci-main.yml'), 'utf8'));
  const steps = workflow.jobs['scripts-tests'].steps;
  const setupGo = steps.findIndex(step => String(step.uses || '').startsWith('actions/setup-go@'));
  const buildHost = steps.findIndex(step => step.run === 'node packages/aios-native/build.mjs');
  const scriptsTests = steps.findIndex(step => String(step.run || '').includes('npm run test:scripts'));
  assert.ok(setupGo >= 0 && buildHost > setupGo && scriptsTests > buildHost,
    'Go setup and host build must precede the native-backed scripts tests');
});
