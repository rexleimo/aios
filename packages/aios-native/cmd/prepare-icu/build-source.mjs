import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {spawnSync} from 'node:child_process';
import {cachedArchive, defaultCacheDirectory, requireHash, sha256} from './archive.mjs';
import {bundleManifest, distribution} from './prepare.mjs';

function run(command, args, cwd, env) {
  const result = spawnSync(command, args, {cwd, env, windowsHide:true, encoding:'utf8', timeout:600_000, maxBuffer:32*1024*1024});
  if (result.error) throw result.error;
  if (result.status !== 0) throw new Error(`ICU source build failed (${command}): ${result.stderr}\n${result.stdout}`);
}

/** Native CI build candidate. Runtime C-ABI/version/parity tests remain mandatory. */
export async function buildICUFromSource({outputDirectory, cacheDirectory = defaultCacheDirectory, platform = process.platform, arch = process.arch, jobs = 4} = {}) {
  if (!outputDirectory || platform !== process.platform || arch !== process.arch || !['linux','darwin'].includes(platform) || !['x64','arm64'].includes(arch)) {
    throw new Error('ICU source builder requires a native Linux/macOS x64/arm64 CI host and outputDirectory; other targets need a separately validated native build');
  }
  if (!Number.isInteger(jobs) || jobs < 1 || jobs > 32) throw new Error('ICU source jobs must be an integer from 1 to 32');
  const archive = await cachedArchive(distribution.source, cacheDirectory);
  const tempRoot = path.join(os.tmpdir(), 'opencode');
  fs.mkdirSync(tempRoot, {recursive:true});
  const work = fs.mkdtempSync(path.join(tempRoot, 'icu-source-'));
  const output = path.resolve(outputDirectory, `${platform}-${arch}`);
  if (fs.existsSync(output)) throw new Error(`ICU source build output already exists: ${output}`);
  let staging;
  try {
    run('tar', ['-xf', archive, '-C', work], work, process.env);
    const source = path.join(work, 'icu');
    const license = fs.readFileSync(path.join(source, 'LICENSE'));
    requireHash(license, distribution.source.licenseSHA256, 'pinned ICU source LICENSE');
    const build = path.join(work, 'build');
    const install = path.join(work, 'install');
    fs.mkdirSync(build);
    const env = {...process.env};
    if (platform === 'darwin') env.MACOSX_DEPLOYMENT_TARGET ||= '11.0';
    run('sh', [path.join(source, 'source', 'runConfigureICU'), platform === 'darwin' ? 'MacOSX' : 'Linux', `--prefix=${install}`, '--enable-shared', '--disable-static', '--with-data-packaging=library', '--disable-tests', '--disable-samples', '--enable-rpath'], build, env);
    run('make', [`-j${jobs}`], build, env);
    run('make', ['install'], build, env);
    fs.mkdirSync(path.dirname(output), {recursive:true});
    staging = fs.mkdtempSync(path.join(path.dirname(output), '.icu-source-'));
    const names = platform === 'darwin'
      ? {data:'libicudata.78.3.dylib', common:'libicuuc.78.3.dylib', i18n:'libicui18n.78.3.dylib'}
      : {data:'libicudata.so.78.3', common:'libicuuc.so.78.3', i18n:'libicui18n.so.78.3'};
    for (const name of Object.values(names)) fs.copyFileSync(path.join(install, 'lib', name), path.join(staging, name));
    if (platform === 'darwin') {
      for (const name of Object.values(names)) {
        const file = path.join(staging, name);
        run('install_name_tool', ['-id', `@rpath/${name}`, file], work, env);
        for (const dependency of Object.values(names)) {
          const middle = dependency.replace('.78.3.', '.78.');
          for (const old of [path.join(install, 'lib', middle), middle]) {
            run('install_name_tool', ['-change', old, `@loader_path/${dependency}`, file], work, env);
          }
        }
        // Apple Silicon 修改后的 dylib 需重新做本地 ad-hoc 签名；发布签名由 CI 另管。
        run('codesign', ['--force', '--sign', '-', file], work, env);
      }
    }
    fs.writeFileSync(path.join(staging, 'LICENSE'), license);
    const files = {};
    for (const [role, name] of Object.entries({...names, license:'LICENSE'})) files[role] = {name, sha256:sha256(fs.readFileSync(path.join(staging, name)))};
    fs.writeFileSync(path.join(staging, 'manifest.json'), JSON.stringify(bundleManifest(`${platform}-${arch}`, files, distribution.source.sha256), null, 2)+'\n');
    fs.renameSync(staging, output);
    return output;
  } finally {
    if (staging) fs.rmSync(staging, {recursive:true, force:true});
    fs.rmSync(work, {recursive:true, force:true});
  }
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    if (process.argv.length !== 4 || process.argv[2] !== '--output') throw new Error('Usage: node build-source.mjs --output <bundle-root>');
    console.log(JSON.stringify({event:'icu-source-bundle-built', directory:await buildICUFromSource({outputDirectory:process.argv[3]}), validation:'native runtime/version/parity checks required'}));
  } catch (error) { console.error(JSON.stringify({event:'icu-source-build-error', message:error.message})); process.exitCode = 1; }
}
