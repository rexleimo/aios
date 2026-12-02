import path from 'node:path';
import {pathToFileURL} from 'node:url';
const [original,file]=process.argv.slice(2);
const {withRegistryWriteLock}=await import(pathToFileURL(path.join(original,'scripts/lib/tooling/model-router/entry/registry.mjs')).href);
await withRegistryWriteLock(file,async()=>{const released=new Promise(resolve=>{process.stdin.once('data',resolve);process.stdin.once('end',resolve)});process.stdout.write('ORIGINAL_LOCK_HELD\n');await released});
process.stdout.write('ORIGINAL_LOCK_RELEASED\n');
