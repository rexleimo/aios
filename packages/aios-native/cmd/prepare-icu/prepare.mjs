import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {cachedArchive, defaultCacheDirectory, readArchiveMember, requireHash, sha256} from './archive.mjs';

function freezePins(value) {
  if (value && typeof value === 'object') {
    for (const child of Object.values(value)) freezePins(child);
    Object.freeze(value);
  }
  return value;
}
export const distribution = freezePins(JSON.parse(fs.readFileSync(new URL('./manifest.json', import.meta.url), 'utf8')));
const pending = new Map();

function targetPin(platform, arch) {
  const key = `${platform}-${arch}`;
  const pin = distribution.targets[key];
  if (!pin) throw new Error(`ICU has no verified downloadable bundle for ${key}; build from pinned source with build-source.mjs (${distribution.source.sha256})`);
  return {key, pin};
}

export function bundleManifest(platform, files, archiveSha256) {
  const {schemaVersion, icu, unicode, data, cldr, symbolSuffix} = distribution;
  return {schemaVersion, platform, icu, unicode, data, cldr, symbolSuffix, archiveSha256, sourceArchiveSha256:distribution.source.sha256, files};
}

export function inspectICU(directory, {platform = process.platform, arch = process.arch} = {}) {
  const {key, pin} = targetPin(platform, arch);
  const raw = fs.readFileSync(path.join(directory, 'manifest.json'));
  const manifest = JSON.parse(raw);
  const expectedFiles = Object.fromEntries(Object.entries(pin.files).map(([role, {name, sha256}]) => [role, {name, sha256}]));
  const expected = bundleManifest(key, expectedFiles, pin.sha256);
  if (JSON.stringify(manifest) !== JSON.stringify(expected)) throw new Error(`ICU prepared manifest mismatch: ${directory}`);
  for (const file of Object.values(expectedFiles)) {
    const filename = path.join(directory, file.name);
    if (!fs.lstatSync(filename).isFile() || fs.lstatSync(filename).isSymbolicLink()) throw new Error(`ICU payload must be a regular file: ${filename}`);
    requireHash(fs.readFileSync(filename), file.sha256, filename);
  }
  return {...manifest, directory:path.resolve(directory), manifestSha256:sha256(raw)};
}

async function prepare(options) {
  const {platform = process.platform, arch = process.arch, outputDirectory, cacheDirectory = defaultCacheDirectory} = options;
  if (!outputDirectory) throw new Error('ICU preparation requires outputDirectory');
  const {key, pin} = targetPin(platform, arch);
  const parent = path.resolve(outputDirectory);
  const directory = path.join(parent, key);
  if (fs.existsSync(directory)) {
    inspectICU(directory, {platform, arch});
    return directory;
  }
  const archive = await cachedArchive(pin, path.resolve(cacheDirectory));
  fs.mkdirSync(parent, {recursive:true});
  const staging = fs.mkdtempSync(path.join(parent, `.${key}-`));
  try {
    const files = {};
    for (const [role, entry] of Object.entries(pin.files)) {
      const raw = readArchiveMember(archive, entry.member);
      requireHash(raw, entry.sha256, entry.member);
      fs.writeFileSync(path.join(staging, entry.name), raw, {flag:'wx'});
      files[role] = {name:entry.name, sha256:entry.sha256};
    }
    fs.writeFileSync(path.join(staging, 'manifest.json'), JSON.stringify(bundleManifest(key, files, pin.sha256), null, 2)+'\n', {flag:'wx'});
    inspectICU(staging, {platform, arch});
    // 并发准备相同固定版本时，只复用完整且校验成功的先完成者。
    try { fs.renameSync(staging, directory); }
    catch (error) {
      if (!fs.existsSync(directory)) throw error;
      inspectICU(directory, {platform, arch});
    }
    return directory;
  } finally { fs.rmSync(staging, {recursive:true, force:true}); }
}

/** Prepare verified official assets before build/install. Never called by Go service startup. */
export async function prepareICU(options = {}) {
  const key = JSON.stringify([options.platform || process.platform, options.arch || process.arch, options.outputDirectory && path.resolve(options.outputDirectory)]);
  if (pending.has(key)) return pending.get(key);
  const operation = prepare(options);
  pending.set(key, operation);
  try { return await operation; } finally { pending.delete(key); }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const options = {};
    const keys = {'--platform':'platform','--arch':'arch','--output':'outputDirectory','--cache':'cacheDirectory'};
    for (let i = 2; i < process.argv.length; i += 2) {
      const key = keys[process.argv[i]];
      if (!key || !process.argv[i+1]) throw new Error('Usage: node prepare.mjs --output <directory> [--platform win32|linux] [--arch x64] [--cache <directory>]');
      options[key] = process.argv[i+1];
    }
    const directory = await prepareICU(options);
    console.log(JSON.stringify({event:'icu-bundle-prepared', directory, ...inspectICU(directory, options)}));
  } catch (error) {
    console.error(JSON.stringify({event:'icu-bundle-error', message:error.message}));
    process.exitCode = 1;
  }
}
