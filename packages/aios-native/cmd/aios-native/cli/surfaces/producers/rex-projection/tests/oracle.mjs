import fs from 'node:fs';
import {pathToFileURL} from 'node:url';
const [root,input]=process.argv.slice(2),q=JSON.parse(fs.readFileSync(input)),logs=[];
const {installRexClientProjections}=await import(pathToFileURL(root+'/scripts/lib/clients/rex-harness/client-projection.mjs'));
try{const result=await installRexClientProjections({...q,io:{log:s=>logs.push(s)}});process.stdout.write(JSON.stringify({result,logs})+'\n')}catch(e){process.stdout.write(JSON.stringify({error:{name:e.name,message:e.message},logs})+'\n')}
