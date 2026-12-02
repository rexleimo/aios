import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
const request=JSON.parse(fs.readFileSync(process.argv[2]));
const source=await import(pathToFileURL(path.join(request.originalRoot,'scripts/lib/tooling/components/codemap/ensure.mjs')).href);
const logs=[];const started=Date.now();const result=await source.ensureCodemapInstalled({projectRoot:request.workspace,rootDir:request.rootDir,env:process.env,io:{log:text=>logs.push(String(text)),warn:text=>logs.push(String(text))}});
fs.writeFileSync(request.output,JSON.stringify({result,logs,span:{start:started,end:Date.now()},identity:{node:process.version,icu:process.versions.icu,unicode:process.versions.unicode,tz:process.versions.tz}},null,2)+'\n',{flag:'wx'});
