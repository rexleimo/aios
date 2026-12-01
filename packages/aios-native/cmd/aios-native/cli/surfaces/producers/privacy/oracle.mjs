import {pathToFileURL} from 'node:url';
const [root,file]=process.argv.slice(2);
const {commandInit}=await import(pathToFileURL(root+'/scripts/lib/environment/privacy-guard/commands.mjs'));
commandInit({path:file,enable:true});
