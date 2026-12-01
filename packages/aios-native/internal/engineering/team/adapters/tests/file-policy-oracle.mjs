import path from 'node:path';
import {pathToFileURL} from 'node:url';
let input='';for await(const chunk of process.stdin)input+=chunk;
const {inputs}=JSON.parse(input);
const {evaluatePhaseFilePolicy}=await import(pathToFileURL(path.join(process.env.AIOS_MEMO_ORACLE_ROOT,'scripts/lib/execution/harness/team/subagent-runtime/context/file-policy.mjs')));
process.stdout.write(JSON.stringify(evaluatePhaseFilePolicy({filesTouched:inputs.filesTouched},{canEditFiles:inputs.canEditFiles,ownedPathPrefixes:inputs.ownedPathPrefixes},null)));
