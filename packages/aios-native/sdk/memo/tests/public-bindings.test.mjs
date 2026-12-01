import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import manifest from '../generated/exports.json' with { type: 'json' };
import { NativeMemoClient, installMemoNativeClient, closeMemoNativeClient } from '../generated/entry.mjs';

const executable=process.argv[2],frozen=process.env.AIOS_MEMO_ORACLE_ROOT;
const sourceRoot=fileURLToPath(new URL('../../../../..',import.meta.url));
const workspace=fs.mkdtempSync(path.join(process.env.TEMP,'memo-public-esm-'));
const importNative=file=>import(new URL('../generated/modules/'+file,import.meta.url));
const moduleCache=new Map();let declarations=0,assertions=0;
try{
  const normalizers=await importNative('storage/base/normalizers.mjs');
  assert.throws(()=>normalizers.normalizeLimit(12n),/not installed/u);assertions++;
  const client=new NativeMemoClient({executable,cwd:workspace});installMemoNativeClient(client);installMemoNativeClient(client);
  for(const declaration of manifest.declarations){
    if(!moduleCache.has(declaration.module))moduleCache.set(declaration.module,[await importNative(declaration.module),await import(pathToFileURL(path.join(frozen,'scripts/lib/memory/memo',declaration.module)))]);
    const [actual,source]=moduleCache.get(declaration.module),left=actual[declaration.name],right=source[declaration.name];
    assert.equal(typeof left,typeof right,declaration.definition);
    if(typeof left==='function'){assert.equal(left.constructor.name,right.constructor.name,declaration.definition);assert.equal(left.length,right.length,declaration.definition)}else{
      const descriptor=manifest.definitions.find(row=>row.definition===declaration.definition);
      if(descriptor.runtimePath){assert.equal(right,path.resolve(frozen,descriptor.runtimePath));assert.equal(left,path.resolve(sourceRoot,descriptor.runtimePath))}else assert.deepEqual(left,right,declaration.definition);
    }
    declarations++;
  }
  assert.equal(declarations,303);assertions++;
  const storage=await importNative('storage.mjs'),index=await importNative('index.mjs'),loader=await importNative('cli/core/storage-api.mjs');
  assert.equal(index.appendMemoEvent,storage.appendMemoEvent);assert.equal(await loader.loadMemoStorageApi(),storage);assertions+=2;
  assert.equal(normalizers.normalizeLimit(12n),12);assertions++;
  const writer=await importNative('storage/events/events-write.mjs'),reader=await importNative('storage/events/events-read.mjs');
  const turn={n:1n},event=writer.createMemoEvent({storage:'file',space:'default',text:'public binding fixture',turn,eventId:'fixed',seq:1,ts:'2026-01-01T00:00:00.000Z'});assert.equal(event.turn,turn);assertions++;
  await writer.appendMemoEvent({workspaceRoot:workspace,text:'public native binding fixture'});
  assert.equal((await reader.collectEvents(workspace,{storage:'file'})).events[0].text,'public native binding fixture');assertions++;
  await closeMemoNativeClient();assert.throws(()=>normalizers.normalizeLimit(12n),/not installed/u);assertions++;
}finally{await closeMemoNativeClient();fs.rmSync(workspace,{recursive:true,force:true})}
console.log(JSON.stringify({status:'PASS',declarations,modules:moduleCache.size,assertions,actualESMNamespaces:true,explicitNativeInstallation:true,nodeBusinessFallback:false,configurationCutover:false,canonicalReceipt:false}));
