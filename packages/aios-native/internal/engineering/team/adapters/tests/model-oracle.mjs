import path from 'node:path';
import {pathToFileURL} from 'node:url';
let input='';for await(const chunk of process.stdin)input+=chunk;
const {worker,route,env}=JSON.parse(input);
const api=await import(pathToFileURL(path.join(process.env.AIOS_MEMO_ORACLE_ROOT,'scripts/lib/execution/harness/team/subagent-runtime/context/client-args.mjs')));
const client=api.resolveExecutionClientId(worker,route,env);
process.stdout.write(JSON.stringify({client,args:api.buildRoutedExtraArgs(client,route,env)}));
