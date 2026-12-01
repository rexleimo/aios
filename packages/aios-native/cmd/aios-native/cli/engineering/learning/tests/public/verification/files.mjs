import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';

function locateRoot(){let p=path.dirname(fileURLToPath(import.meta.url));for(let i=0;i<12;i++,p=path.dirname(p))if(fs.existsSync(path.join(p,'packages/aios-native/go.mod'))&&fs.existsSync(path.join(p,'scripts/aios.mjs')))return p;throw Error('fixed repository root unavailable');}
export const root=locateRoot(),planning=path.join(root,'.aios/planning/go-native'),nativeRoot=path.join(root,'dist/native');
const sourceBase=path.resolve(path.dirname(fileURLToPath(import.meta.url)),'..');
const draftBase=path.join(planning,'learning-native-public-drafts');
const permanentBase=path.join(root,'packages/aios-native/cmd/aios-native/cli/engineering/learning/tests/public');
if(sourceBase!==draftBase&&sourceBase!==permanentBase)throw Error('checker must execute from one of the two fixed admitted source locations');
export const ownerPrefix=sourceBase===permanentBase?'learning-native-permanent':'learning-native-public';
export const inputManifestFile=path.join(planning,ownerPrefix+'-inputs-final.json');
export const binaryFile=path.join(nativeRoot,process.platform==='win32'?'aios-native.exe':'aios-native');
export const activationId='991a83bb-1f30-4737-b397-6bad6bdbf2e3',workItemKey='turn:opencode:anonymous:ef7159d299caad80';
export const hash=b=>crypto.createHash('sha256').update(b).digest('hex');
export const load=p=>JSON.parse(fs.readFileSync(p,'utf8'));
export function within(base,file){const r=path.relative(path.resolve(base),path.resolve(file));return r!==''&&r!=='..'&&!r.startsWith('..'+path.sep)&&!path.isAbsolute(r);}
export function relativeFile(base,name){if(typeof name!=='string'||!name||path.isAbsolute(name)||!within(base,path.resolve(base,name)))throw Error('relative path escapes fixed root');return path.resolve(base,name);}
export function bind(p){const file=path.resolve(p),stat=fs.lstatSync(file);if(!stat.isFile()||stat.isSymbolicLink())throw Error('regular non-symlink file required');const b=fs.readFileSync(file);return {path:file,sha256:hash(b),bytes:b.length};}
export function verifyBindings(rows){for(const row of rows){if(!/^[a-f0-9]{64}$/.test(row.sha256)||bind(row.path).sha256!==row.sha256)throw Error(`bound input drift: ${row.path}`);}return rows;}
export function equalFacts(a,b){const select=rows=>rows.map(r=>({path:path.resolve(r.path),sha256:r.sha256})).sort((x,y)=>x.path.localeCompare(y.path));
  const left=select(a),right=select(b);if(new Set(left.map(r=>r.path)).size!==left.length||new Set(right.map(r=>r.path)).size!==right.length||JSON.stringify(left)!==JSON.stringify(right))throw Error('bound fact sets differ');}
export function uniqueRecord(kind,value){if(!/^[a-z0-9-]+$/.test(kind))throw Error('invalid report kind');const file=path.join(planning,`${ownerPrefix}-${kind}-${crypto.randomUUID()}.json`);
  fs.writeFileSync(file,JSON.stringify(value,null,2)+'\n',{flag:'wx'});return bind(file);}
export function rawRecord(kind,bytes){if(!/^[a-z0-9-]+$/.test(kind))throw Error('invalid raw kind');const file=path.join(planning,`${ownerPrefix}-${kind}-${crypto.randomUUID()}.bin`);fs.writeFileSync(file,bytes,{flag:'wx'});return bind(file);}
export function protectedFiles(){return fs.readdirSync(planning).filter(n=>/^(learning-native-(?:test-|design-|parent-)|secondary-native-audit-)/.test(n)).sort().map(n=>bind(path.join(planning,n)));}
export function verifyHistory(freeze){equalFacts(protectedFiles(),freeze.files);verifyBindings(freeze.files);for(const r of freeze.sourceRefs){const b=fs.readFileSync(relativeFile(root,r.path));
  if(hash(b)!==r.sha256||hash(b.toString().split(/\r?\n/).slice(r.from-1,r.to).join('\n'))!==r.rangeSha256)throw Error(`frozen source/range drift: ${r.path}`);}return true;}
export function validateActiveInputs(entries,active){for(const p of active)if(!entries.some(r=>path.resolve(r.path)===p&&r.sha256===bind(p).sha256))throw Error(`executed checker file absent from input bindings: ${p}`);}
export function activeCheckerFiles(){return ['./files.mjs','./contract.mjs','./build.mjs','./closure.mjs','./admission.mjs','../check.mjs','../controls.mjs',
 '../fixture/owned.mjs','../fixture/capture.mjs','../fixture/node-guard.mjs','../fixture/scenario.json','../oracle/calibrate.mjs'].map(p=>fileURLToPath(new URL(p,import.meta.url)));}
export function verifyOwnInputs(){const p=inputManifestFile,manifest=load(p);verifyBindings(manifest.files);
 validateActiveInputs(manifest.files,activeCheckerFiles());return [bind(p),...manifest.files];}
