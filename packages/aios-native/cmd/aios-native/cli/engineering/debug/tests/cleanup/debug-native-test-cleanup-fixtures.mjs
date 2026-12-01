// Real argv transport to an inert recorder, never grep, shell or file discovery.
import fs from 'node:fs';
import path from 'node:path';
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { artifact,ownedTemp,removeOwned,safeChildEnv,sha } from '../oracle/debug-native-test-records.mjs';

const options=['-rl','--include=*.ts','--include=*.tsx','--include=*.js','--include=*.jsx','--include=*.py','--include=*.go','--include=*.rs'];
export const discoveryCases=[
  {id:'ARGV-spaces',sessionId:'s',workspace:'space dir'},
  {id:'ARGV-bre',sessionId:'s.[0]',workspace:'workspace'},
  {id:'ARGV-balanced-quote',sessionId:"s''",workspace:"quoted''root"},
  {id:'ARGV-command-data',sessionId:'s',workspace:"x'; synthetic_command; echo '"},
  {id:'ARGV-substitution-data',sessionId:'$(synthetic_command);`synthetic_command`',workspace:'workspace'},
  {id:'ARGV-leading-option',sessionId:'s',workspace:'--synthetic-option'},
];
const directory=ownedTemp(),observations=[];
const helper="process.stdout.write(JSON.stringify(process.argv.slice(2)));\n";
const fixture=path.join(directory,'inert-recorder.cjs');fs.writeFileSync(fixture,helper);
const record={schemaVersion:1,kind:'debug-native.inert-argv-fixtures.v1',observedAt:new Date().toISOString(),node:process.version,helperSha256:sha(helper),observations,
  classification:'FIXTURE_TRANSPORT_ONLY_NOT_GO_DISCOVERY_PASS',programUnderTest:process.execPath,selectedProductProgram:'grep',resources:{shells:0,grepProcesses:0,sockets:0,realDiscovery:0},cleanup:{path:directory,removed:false}};
try {
  for(const item of discoveryCases) {
    const args=[...options,'-e',`DH:${item.sessionId}`,'--',item.workspace];
    const raw=spawnSync(process.execPath,[fixture,...args],{cwd:directory,env:safeChildEnv(directory),shell:false,windowsHide:true,timeout:5000,encoding:'utf8'});
    assert.equal(raw.error,undefined);assert.equal(raw.status,0);assert.deepEqual(JSON.parse(raw.stdout),args);
    observations.push({id:item.id,status:'PASS_INERT_TRANSPORT',command:{executable:process.execPath,args:[fixture,...args],cwd:directory,shell:false},stdout:raw.stdout,stderr:raw.stderr,exitCode:raw.status,stdoutSha256:sha(raw.stdout),stderrSha256:sha(raw.stderr),goDiscovery:'NOT_RUN'});
  }
  record.expectedGoFaultCases=[
    {id:'QUOTE-unterminated',sessionId:"s'",workspace:'ordinary',legacyDialect:'POSIX',expected:{invocations:0,paths:[]},status:'SPECIFIED_NOT_RUN'},
    {id:'GREP-exit2-partial',injected:{exitCode:2,stdout:'@WORKSPACE@/a.ts\n',stderr:'ignored'},expected:{paths:['@WORKSPACE@/a.ts']},status:'SPECIFIED_NOT_RUN'},
    {id:'GREP-no-match',injected:{exitCode:1,stdout:''},expected:{paths:[]},status:'SPECIFIED_NOT_RUN'},
    {id:'GREP-bad-regex',injected:{exitCode:2,stdout:'',stderr:'ignored'},expected:{paths:[]},status:'SPECIFIED_NOT_RUN'},
    ...['ENOENT','TIMEOUT_10000MS','CAPTURE_OVER_1048576'].map(kind=>({id:`GREP-${kind}`,injected:{failure:kind},expected:{paths:[]},status:'SPECIFIED_NOT_RUN'})),
  ];
  record.valid=true;
} finally {record.cleanup.removed=removeOwned(directory);artifact('debug-native-test-cleanup-observations.json',record);}
console.log(JSON.stringify({valid:record.valid,observations:observations.length,classification:record.classification,cleanup:record.cleanup}));
