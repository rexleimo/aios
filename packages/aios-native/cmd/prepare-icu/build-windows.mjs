import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {execFileSync, spawn} from 'node:child_process';
import {cachedArchive, defaultCacheDirectory, requireHash, sha256} from './archive.mjs';
import {bundleManifest, distribution} from './prepare.mjs';

const payloadNames = {data:'icudt78.dll', common:'icuuc78.dll', i18n:'icuin78.dll'};
const osLibraries = new Set(['kernel32.dll','advapi32.dll','ntdll.dll','user32.dll','ws2_32.dll','bcrypt.dll','crypt32.dll','ole32.dll','shell32.dll','shlwapi.dll','secur32.dll','version.dll','normaliz.dll','ucrtbase.dll']);

export function inspectPE(filename) {
  const raw = fs.readFileSync(filename);
  const pe = raw.readUInt32LE(0x3c);
  if (raw.readUInt16LE(0) !== 0x5a4d || raw.readUInt32LE(pe) !== 0x4550) throw new Error(`Invalid PE: ${filename}`);
  const machine = raw.readUInt16LE(pe+4);
  const optional = pe+24;
  if (machine !== 0x8664 || raw.readUInt16LE(optional) !== 0x20b) throw new Error(`ICU static CRT requires AMD64 PE32+: ${filename}`);
  const sections = [];
  let section = optional+raw.readUInt16LE(pe+20);
  for (let i=0; i<raw.readUInt16LE(pe+6); i++, section+=40) {
    sections.push({rva:raw.readUInt32LE(section+12), size:Math.max(raw.readUInt32LE(section+8),raw.readUInt32LE(section+16)), offset:raw.readUInt32LE(section+20)});
  }
  const offset = rva => {
    const found = sections.find(s=>rva>=s.rva && rva<s.rva+s.size);
    if (!found) throw new Error(`Invalid PE RVA ${rva}: ${filename}`);
    return found.offset+rva-found.rva;
  };
  const stringAt = rva => {
    const start = offset(rva);
    const end = raw.indexOf(0,start);
    if (end<start || end-start>4096) throw new Error('Invalid PE string');
    return raw.toString('ascii',start,end);
  };
  const directory = index => ({rva:raw.readUInt32LE(optional+112+index*8), size:raw.readUInt32LE(optional+116+index*8)});
  const imports = [];
  const normal = directory(1);
  if (normal.rva) for (let at=offset(normal.rva), n=0; n<2048; at+=20,n++) {
    if (!raw.readUInt32LE(at) && !raw.readUInt32LE(at+12)) break;
    imports.push(stringAt(raw.readUInt32LE(at+12)));
  }
  const delayImports = [];
  const delay = directory(13);
  if (delay.rva) for (let at=offset(delay.rva), n=0; n<2048; at+=32,n++) {
    const attributes = raw.readUInt32LE(at), name = raw.readUInt32LE(at+4);
    if (!name) break;
    if (!(attributes&1)) throw new Error('Unsupported VA-based PE delay import; cannot certify closure');
    delayImports.push(stringAt(name));
  }
  const forwarders = [];
  const exports = directory(0);
  if (exports.rva) {
    const table = offset(exports.rva);
    const count = raw.readUInt32LE(table+20);
    const addresses = offset(raw.readUInt32LE(table+28));
    for (let i=0; i<count; i++) {
      const address = raw.readUInt32LE(addresses+i*4);
      if (address>=exports.rva && address<exports.rva+exports.size) forwarders.push(stringAt(address));
    }
  }
  return {name:path.basename(filename), machine:'AMD64', bytes:raw.length, sha256:sha256(raw), imports, delayImports, forwarders};
}

export function verifyStaticImportClosure(directory) {
  const libraries = Object.values(payloadNames).map(name=>inspectPE(path.join(directory,name)));
  const local = new Set(libraries.map(x=>x.name.toLowerCase()));
  for (const library of libraries) {
    const dependencies = [...library.imports,...library.delayImports,...library.forwarders.map(x=>x.split('.')[0]+'.dll')];
    for (const name of dependencies) {
      if (/^(?:msvcp|msvcr|vcruntime|concrt|vcomp).*\.dll$/i.test(name)) throw new Error(`Dynamic CRT dependency rejected: ${library.name} -> ${name}`);
      if (!local.has(name.toLowerCase()) && !osLibraries.has(name.toLowerCase()) && !/^(?:api|ext)-ms-win-/i.test(name)) {
        throw new Error(`Uncertified non-OS dependency: ${library.name} -> ${name}`);
      }
    }
  }
  return libraries;
}

// 固定源包的显式 Release 配置才可修改，Debug 和安装目录完全不动。
export function patchReleaseCRT(source) {
  let replacements = 0;
  const text = source.replace(/<ItemDefinitionGroup\b([^>]*)>[\s\S]*?<\/ItemDefinitionGroup>/g,(group,attributes)=>{
    const condition = /\bCondition="([^"]+)"/.exec(attributes)?.[1] || '';
    if (!/==\s*'Release(?:\||')/.test(condition)) return group;
    return group.replace(/(<RuntimeLibrary>\s*)MultiThreadedDLL(\s*<\/RuntimeLibrary>)/g,(_,a,b)=>{ replacements++; return a+'MultiThreaded'+b; });
  });
  return {text,replacements};
}

function discoverTools() {
  const vswhere = path.join(process.env['ProgramFiles(x86)'] || 'C:/Program Files (x86)','Microsoft Visual Studio/Installer/vswhere.exe');
  if (!fs.existsSync(vswhere)) throw new Error('VS2022 vswhere is unavailable; install/build-tool changes are not automatic');
  const instances = JSON.parse(execFileSync(vswhere,['-latest','-products','*','-version','[17.0,18.0)','-requires','Microsoft.VisualStudio.Component.VC.Tools.x86.x64','-format','json'],{encoding:'utf8',windowsHide:true}));
  const installation = instances[0];
  if (!installation) throw new Error('Installed VS2022 C++ x64 toolset not found');
  const batch = path.join(installation.installationPath,'Common7/Tools/VsDevCmd.bat');
  if (/["\r\n%]/.test(batch)) throw new Error('Unsupported VS batch path');
  const command = `call "${batch}" -no_logo -arch=amd64 -host_arch=amd64 >nul && set`;
  const output = execFileSync(process.env.ComSpec || 'cmd.exe',['/d','/v:off','/s','/c',command],{encoding:'utf8',windowsHide:true,windowsVerbatimArguments:true,timeout:60_000});
  const env = {...process.env};
  for (const line of output.split(/\r?\n/)) { const at=line.indexOf('='); if(at>0) env[line.slice(0,at)]=line.slice(at+1); }
  const msbuild = path.join(installation.installationPath,'MSBuild/Current/Bin/MSBuild.exe');
  const compiler = path.join(env.VCToolsInstallDir,'bin/Hostx64/x64/cl.exe');
  const linker = path.join(env.VCToolsInstallDir,'bin/Hostx64/x64/link.exe');
  for (const file of [msbuild,compiler,linker]) if (!fs.existsSync(file)) throw new Error(`Required installed tool missing: ${file}`);
  return {env,msbuild,compiler,linker,identity:{installationPath:installation.installationPath,installationVersion:installation.installationVersion,msbuild,compiler,linker,vcToolsVersion:env.VCToolsVersion,windowsSDKVersion:env.WindowsSDKVersion,windowsSDKDirectory:env.WindowsSdkDir}};
}

function run(command,args,{cwd,env,log,stage,onProgress,timeout=600_000}) {
  return new Promise((resolve,reject)=>{
    const started = Date.now();
    const stream = fs.createWriteStream(log);
    const child = spawn(command,args,{cwd,env,windowsHide:true,stdio:['ignore','pipe','pipe']});
    let tail = '', timedOut = false;
    const receive = chunk => { stream.write(chunk); tail=(tail+chunk.toString('utf8')).slice(-4096); };
    child.stdout.on('data',receive); child.stderr.on('data',receive);
    const progress = () => onProgress?.({event:'icu-static-crt-progress',stage,pid:child.pid,elapsedMs:Date.now()-started,log,lastLine:tail.trim().split(/\r?\n/).at(-1)});
    progress();
    const interval = setInterval(progress,30_000);
    const limit = setTimeout(()=>{timedOut=true;spawn('taskkill.exe',['/PID',String(child.pid),'/T','/F'],{windowsHide:true,stdio:'ignore'});},timeout);
    child.once('error',error=>{clearInterval(interval);clearTimeout(limit);stream.end();reject(error);});
    child.once('close',code=>{
      clearInterval(interval);clearTimeout(limit);
      stream.end(()=>{
        const receipt={command,args,cwd,stage,exitCode:code,timedOut,durationMs:Date.now()-started,log};
        if(code!==0 || timedOut) reject(Object.assign(new Error(`ICU ${stage} failed (exit ${code}, timeout ${timedOut}); ${log}\n${tail}`),{receipt}));
        else resolve(receipt);
      });
    });
  });
}

/** Build an isolated Windows-x64 /MT candidate; never updates the official bundle. */
export async function buildWindowsICU({outputDirectory,cacheDirectory=defaultCacheDirectory,workRoot=path.join(os.tmpdir(),'opencode'),jobs=2,keepWork=false,onProgress}={}) {
  if (process.platform!=='win32' || process.arch!=='x64') throw new Error('ICU static-CRT builder currently requires a native Windows x64 host');
  if (!outputDirectory || !Number.isInteger(jobs) || jobs<1 || jobs>4) throw new Error('outputDirectory and jobs (1..4) are required');
  const output = path.resolve(outputDirectory,'win32-x64');
  const official = path.resolve(path.dirname(fileURLToPath(import.meta.url)),'../../../..','dist/native/icu');
  const relative = path.relative(official,output).toLowerCase();
  if (!relative || !relative.startsWith('..') && !path.isAbsolute(relative)) throw new Error('Refusing to write inside the official dist/native/icu bundle');
  if (fs.existsSync(output)) throw new Error(`Candidate output already exists: ${output}`);
  const tools = discoverTools();
  const archive = await cachedArchive(distribution.source,path.resolve(cacheDirectory));
  fs.mkdirSync(workRoot,{recursive:true});
  const work = fs.mkdtempSync(path.join(workRoot,'icu-static-crt-'));
  const receipt = {schemaVersion:1,kind:'icu-windows-static-crt',sourceURL:distribution.source.url,sourceArchiveSha256:distribution.source.sha256,toolchain:tools.identity,jobs,workDirectory:work,commands:[],patchedProjects:[],flags:{configuration:'Release',platform:'x64',runtimeLibrary:'MultiThreaded (/MT)',CL_MPCount:2,dataFiltering:false}};
  let staging, success=false;
  const invoke = async (stage,command,args,cwd=work) => {
    const record=await run(command,args,{cwd,env:tools.env,log:path.join(work,stage+'.log'),stage,onProgress});
    receipt.commands.push(record); return record;
  };
  try {
    await invoke('extract', 'tar.exe',['-xf',archive,'-C',work]);
    const source = path.join(work,'icu');
    const license = fs.readFileSync(path.join(source,'LICENSE'));
    requireHash(license,distribution.source.licenseSHA256,'source LICENSE');
    let patch = '';
    const visit = directory => {
      for (const entry of fs.readdirSync(directory,{withFileTypes:true})) {
        const file=path.join(directory,entry.name);
        if(entry.isDirectory()) visit(file);
        else if(entry.name.endsWith('.vcxproj')) {
          const original=fs.readFileSync(file,'utf8');
          const changed=patchReleaseCRT(original);
          if(!changed.replacements) continue;
          const name=path.relative(source,file).replaceAll('\\','/');
          patch+=`--- a/${name}\n+++ b/${name}\n`;
          const before=original.split('\n'),after=changed.text.split('\n');
          for(let i=0;i<before.length;i++) if(before[i]!==after[i]) patch+=`@@ -${i+1},1 +${i+1},1 @@\n-${before[i]}\n+${after[i]}\n`;
          fs.writeFileSync(file,changed.text);
          receipt.patchedProjects.push({path:name,replacements:changed.replacements,beforeSha256:sha256(Buffer.from(original)),afterSha256:sha256(Buffer.from(changed.text))});
        }
      }
    };
    visit(path.join(source,'source'));
    for(const needed of ['common/common.vcxproj','i18n/i18n.vcxproj','stubdata/stubdata.vcxproj','tools/genccode/genccode.vcxproj','tools/toolutil/toolutil.vcxproj']) {
      if(!receipt.patchedProjects.some(x=>x.path==='source/'+needed)) throw new Error(`Required Release CRT project not patched: ${needed}`);
    }
    receipt.patchSha256=sha256(Buffer.from(patch));
    fs.writeFileSync(path.join(work,'static-crt.patch'),patch);
    const diagnostic=path.join(work,'compiler-probe.c');
    fs.writeFileSync(diagnostic,'int aios_icu_compiler_probe(void) { return 0; }\n');
    await invoke('compiler-version',tools.compiler,['/nologo','/Bv','/c',diagnostic,'/Fo'+path.join(work,'compiler-probe.obj')]);
    receipt.compilerVersionOutput=fs.readFileSync(path.join(work,'compiler-version.log'),'utf8');
    await invoke('msbuild',tools.msbuild,[path.join(source,'source/allinone/allinone.sln'),'/m:'+jobs,'/t:common;i18n;genccode','/p:Configuration=Release','/p:Platform=x64','/p:CL_MPCount=2','/p:WindowsTargetPlatformVersion='+tools.env.WindowsSDKVersion.replace(/[\\/]+$/,''),'/nologo','/verbosity:minimal']);
    const dataArchive=path.join(source,'source/data/in/icudt78l.dat');
    const dataRaw=fs.readFileSync(dataArchive);
    receipt.fullDataArchive={path:'source/data/in/icudt78l.dat',bytes:dataRaw.length,sha256:sha256(dataRaw),filtered:false};
    const bin=path.join(source,'bin64');
    await invoke('genccode',path.join(bin,'genccode.exe'),['-o','-e','icudt78','-d',work,dataArchive]);
    const object=path.join(work,'icudt78l_dat.obj');
    if(!fs.existsSync(object)) throw new Error('genccode did not emit the full data COFF object');
    await invoke('link-data',tools.linker,['/NOLOGO','/DLL','/NOENTRY','/MACHINE:X64','/DYNAMICBASE','/NXCOMPAT','/OUT:'+path.join(bin,'icudt78.dll'),object]);
    receipt.libraries=verifyStaticImportClosure(bin);
    fs.mkdirSync(path.dirname(output),{recursive:true});
    staging=fs.mkdtempSync(path.join(path.dirname(output),'.icu-static-crt-'));
    const files={};
    for(const [role,name] of Object.entries(payloadNames)) {fs.copyFileSync(path.join(bin,name),path.join(staging,name));files[role]={name,sha256:sha256(fs.readFileSync(path.join(staging,name)))};}
    fs.writeFileSync(path.join(staging,'LICENSE'),license);
    files.license={name:'LICENSE',sha256:distribution.source.licenseSHA256};
    const manifest=bundleManifest('win32-x64',files,distribution.source.sha256);
    fs.writeFileSync(path.join(staging,'manifest.json'),JSON.stringify(manifest,null,2)+'\n');
    receipt.manifestSha256=sha256(fs.readFileSync(path.join(staging,'manifest.json')));
    receipt.directory=output;
    receipt.validation='PE import/delay-import/forwarder closure excludes external CRT; native Go C-ABI/parity tests still required';
    fs.writeFileSync(path.join(staging,'build-receipt.json'),JSON.stringify(receipt,null,2)+'\n');
    fs.writeFileSync(path.join(staging,'static-crt.patch'),patch);
    fs.renameSync(staging,output);
    success=true;
    return {directory:output,manifest,receipt};
  } catch(error) {
    if(error.receipt) receipt.commands.push(error.receipt);
    receipt.failure=error.message;
    fs.writeFileSync(path.join(work,'failure-receipt.json'),JSON.stringify(receipt,null,2)+'\n');
    throw error;
  } finally {
    if(staging) fs.rmSync(staging,{recursive:true,force:true});
    if(success && !keepWork) fs.rmSync(work,{recursive:true,force:true});
  }
}

if(process.argv[1] && path.resolve(process.argv[1])===fileURLToPath(import.meta.url)) {
  try {
    const options={onProgress:event=>console.log(JSON.stringify(event))};
    const flags={'--output':'outputDirectory','--cache':'cacheDirectory','--work-root':'workRoot','--jobs':'jobs'};
    for(let i=2;i<process.argv.length;i++) {
      if(process.argv[i]==='--keep-work') {options.keepWork=true;continue;}
      const key=flags[process.argv[i]];
      if(!key || !process.argv[i+1]) throw new Error('Usage: node build-windows.mjs --output <candidate-root> [--cache <dir>] [--work-root <temp>] [--jobs 2] [--keep-work]');
      options[key]=key==='jobs'?Number(process.argv[++i]):process.argv[++i];
    }
    const result=await buildWindowsICU(options);
    console.log(JSON.stringify({event:'icu-static-crt-built',directory:result.directory,manifestSha256:result.receipt.manifestSha256,workDirectory:result.receipt.workDirectory}));
  } catch(error) {console.error(JSON.stringify({event:'icu-static-crt-error',message:error.message}));process.exitCode=1;}
}
