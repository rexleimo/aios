#!/usr/bin/env node
import path from 'node:path';
import fs from 'node:fs';
import { fileURLToPath } from 'node:url';
import { assembleNativeDistribution, inspectNativeDistribution, stageNativeDistribution } from './lib/foundation/platform/native-runtime.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function nativeSources(directory, relative = '', excludeCaches = true) {
  return fs.readdirSync(path.join(directory, relative), { withFileTypes: true }).flatMap(entry => {
    if (excludeCaches && ['node_modules', '.git', '.aios', '__pycache__', '.mypy_cache'].includes(entry.name)) return [];
    const file = path.join(relative, entry.name);
    if (entry.isSymbolicLink() || (!entry.isFile() && !entry.isDirectory())) throw new Error('Native build source must be a regular file or directory: ' + file);
    return entry.isDirectory() ? nativeSources(directory, file, excludeCaches) : [file];
  });
}

function physicalPath(filename) {
  try { return fs.realpathSync(filename); }
  catch (error) {
    if (error.code !== 'ENOENT' || path.dirname(filename) === filename) throw error;
    // 中文注释：断链本身存在，不能把它误当成可安全创建的新目录。
    if (fs.existsSync(path.dirname(filename)) && fs.readdirSync(path.dirname(filename)).includes(path.basename(filename))) throw new Error('Native release destination contains a dangling link');
    return path.join(physicalPath(path.dirname(filename)), path.basename(filename));
  }
}

function within(directory, filename) {
  const relative = path.relative(directory, filename);
  return relative === '' || (relative !== '..' && !relative.startsWith('..' + path.sep) && !path.isAbsolute(relative));
}

function checkDestination(destination, target) {
  const relative = path.relative(destination, target);
  let current = destination;
  for (const segment of relative.split(path.sep)) {
    current = path.join(current, segment);
    const entry = fs.lstatSync(current, { throwIfNoEntry: false });
    if (entry && (!entry.isDirectory() || entry.isSymbolicLink())) throw new Error('Native release destination must use regular directories: ' + current);
  }
}

function stageRelease(destination) {
  inspectNativeDistribution(root);
  const moduleRoot = path.join(root, 'packages/aios-native');
  if (!within(fs.realpathSync(root), fs.realpathSync(moduleRoot)) || fs.lstatSync(moduleRoot).isSymbolicLink()) throw new Error('Native build source escapes its root');
  const sources = nativeSources(moduleRoot);
  for (const required of ['go.mod', 'go.sum', 'build.mjs', path.join('cmd/aios-native/main.go')]) {
    if (!sources.includes(required)) throw new Error('Native build source missing: ' + required);
  }
  const moduleDestination = path.join(destination, 'packages/aios-native');
  const nativeDestination = path.join(destination, 'dist/native');
  const destinationPhysical = physicalPath(destination);
  for (const target of [moduleDestination, nativeDestination]) {
    checkDestination(destination, target);
    const actual = physicalPath(target);
    if (!within(destinationPhysical, actual) || actual === destinationPhysical) throw new Error('Native release destination escapes its root');
    for (const source of [fs.realpathSync(moduleRoot), fs.realpathSync(path.join(root, 'dist/native'))]) {
      if (within(actual, source) || within(source, actual)) throw new Error('Native release destination aliases source');
    }
  }
  if (fs.existsSync(nativeDestination)) throw new Error('Native release destination already exists: ' + nativeDestination);
  const hadModule = fs.existsSync(moduleDestination);
  if (hadModule) nativeSources(moduleDestination, '', false);
  // 中文注释：完整预检后在私有树物化两份载荷；提交失败时恢复原模块，不删除用户载荷。
  fs.mkdirSync(destination, { recursive: true });
  const temporary = fs.mkdtempSync(path.join(destination, '.native-release-'));
  const stagedModule = path.join(temporary, 'packages/aios-native');
  const backup = path.join(temporary, 'previous-module');
  let backedUp = false, publishedModule = false, committed = false;
  try {
    if (hadModule) fs.cpSync(moduleDestination, stagedModule, { recursive: true });
    for (const file of sources) {
      const staged = path.join(stagedModule, file), bytes = fs.readFileSync(path.join(moduleRoot, file));
      fs.mkdirSync(path.dirname(staged), { recursive: true });
      fs.writeFileSync(staged, bytes);
      fs.chmodSync(staged, fs.statSync(path.join(moduleRoot, file)).mode);
      if (!fs.readFileSync(staged).equals(bytes)) throw new Error('Native build source stage mismatch: ' + file);
    }
    const result = stageNativeDistribution(root, temporary);
    for (const target of [moduleDestination, nativeDestination]) {
      checkDestination(destination, target);
      if (!within(destinationPhysical, physicalPath(target))) throw new Error('Native release destination changed during staging');
    }
    if (fs.existsSync(nativeDestination)) throw new Error('Native release destination already exists: ' + nativeDestination);
    fs.mkdirSync(path.dirname(moduleDestination), { recursive: true });
    fs.mkdirSync(path.dirname(nativeDestination), { recursive: true });
    if (hadModule) { fs.renameSync(moduleDestination, backup); backedUp = true; }
    fs.renameSync(stagedModule, moduleDestination); publishedModule = true;
    fs.renameSync(result.destination, nativeDestination);
    committed = true;
    return { destination: nativeDestination, targets: result.targets, sourceFiles: sources.length };
  } catch (error) {
    try {
      if (publishedModule) fs.rmSync(moduleDestination, { recursive: true });
      if (backedUp) { fs.renameSync(backup, moduleDestination); backedUp = false; }
    } catch (rollback) { throw new AggregateError([error, rollback], 'Native release rollback failed; original module retained at ' + backup); }
    throw error;
  } finally { if (!backedUp || committed) fs.rmSync(temporary, { recursive: true, force: true }); }
}

try {
  const targets = [];
  let destination;
  for (let index = 2; index < process.argv.length; index += 2) {
    const flag = process.argv[index], value = process.argv[index + 1];
    if (!value || !['--target', '--stage'].includes(flag)) throw new Error('Usage: prepare-native-release.mjs --target <platform-arch> (repeatable) | --stage <destination-root>');
    if (flag === '--target') targets.push(value);
    else {
      if (destination) throw new Error('Only one --stage destination is allowed');
      destination = value;
    }
  }
  if (destination && targets.length) throw new Error('Choose target declaration or staging in one invocation');
  const result = destination ? stageRelease(path.resolve(destination)) : assembleNativeDistribution(root, targets);
  console.log(JSON.stringify({ event: destination ? 'native-release-staged' : 'native-release-declared', ...result }));
} catch (error) {
  console.error(error.message);
  process.exitCode = 1;
}
