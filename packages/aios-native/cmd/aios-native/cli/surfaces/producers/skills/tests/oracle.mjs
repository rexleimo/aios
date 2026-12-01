import fs from 'node:fs';
import path from 'node:path';
import {pathToFileURL} from 'node:url';
const [root,input]=process.argv.slice(2),q=JSON.parse(fs.readFileSync(input));
const load=p=>import(pathToFileURL(root+'/'+p)),logs=[],io={log:s=>logs.push(s),warn:s=>logs.push(s)};
const reply={logs};
try{switch(q.operation){
case 'junction':{const m=await load('scripts/lib/tooling/components/skills/lifecycle/install-targets.mjs');m.installLinkTarget({sourcePath:q.source,targetPath:q.target});break}
case 'install':{const m=await load('scripts/lib/tooling/components/skills/lifecycle/install.mjs');await m.installContextDbSkills({...q.options,io});break}
case 'uninstall':{const m=await load('scripts/lib/tooling/components/skills/lifecycle/uninstall.mjs');await m.uninstallContextDbSkills({...q.options,io});break}
case 'safety':{const m=await load('scripts/lib/tooling/components/skills/safety.mjs');m.assertProjectScopeAllowed(q.root,q.project,q.scope);break}
default:throw Error('unknown explicit oracle operation');
}}catch(e){reply.error={name:e.name,message:e.message,code:e.code??null,refusal:e.refusal??false}}
if(q.target){try{const s=fs.lstatSync(q.target);reply.target={link:s.isSymbolicLink(),directory:s.isDirectory()};if(s.isSymbolicLink())reply.target.destination=fs.readlinkSync(q.target)}catch(e){reply.target={error:e.code}}}
process.stdout.write(JSON.stringify(reply)+'\n');
