// Authored expected public behavior; never inferred from candidate Go output.
const time=1793534400000;
export const log1={id:'l1',timestamp:10,level:'info',message:'Hello <>&',source:{module:'unit',extra:1},sdk:{name:'fixture',version:'1',runtime:'node'},tags:{sessionId:'s'},unknown:{'2':'two','1':'one',raw:'\ud800'}};
export const log2={id:'l2',timestamp:20,level:'error',message:'failure',source:{module:'unit'},sdk:{name:'fixture',version:'1',runtime:'node'},trace:{traceId:'t',spanId:'child'},tags:{sessionId:'s'}};
export const trace={traceId:'t',startTime:10,endTime:20,duration:10,spanCount:1,errorCount:1,rootSpan:{spanId:'root',message:'root',level:'error'},unknown:'kept'};
export const session={sessionId:'s',objective:'seed',status:'active',startedAt:1,updatedAt:1,raw:{preserve:true}};
export const event={eventId:'e1',timestamp:15,kind:'note',level:'info',message:'event',sessionId:'s',trace:{traceId:'t',spanId:'root'},payload:{raw:true}};
export const instrument={sessionId:'s',marker:'DH:s',instrumentedAt:1,files:[{path:'@WORKSPACE@/a.ts',lineCount:1,raw:'first'}]};
export const seed=()=>[{file:'logs/2026-01-02.jsonl',rows:[log1,log2]},{file:'traces/t.json',value:trace},{file:'sessions/s.json',value:session},{file:'events/2026-01-02.jsonl',rows:[event]},{file:'instruments/s.json',value:instrument},{file:'@WORKSPACE@/a.ts',text:'keep\r\n// DH:s\r\nend\r\n'}];
const emptyStats={totalLogs:0,totalTraces:0,errorCount:0,levelCounts:{debug:0,info:0,warn:0,error:0,fatal:0},recentErrors:[]};
export const stats={totalLogs:2,totalTraces:1,errorCount:1,levelCounts:{debug:0,info:1,warn:0,error:1,fatal:0},recentErrors:[{message:'failure',timestamp:20,traceId:'t'}]};
const apiRef='file:packages/debug-hub/src/mcp.ts';
const storeRef='file:packages/debug-hub/src/storage.ts';
const cases=[];
function add(id,family,variant,seam,options) {cases.push({id,family,variant,seam,mode:seam==='tool'||seam==='http'?'pure-and-public-runtime':seam==='store'?'pure-source-and-admitted-Go-store-seam':'admitted-runtime',sourceRefs:[apiRef,storeRef],...options});}
function tool(id,variant,name,args,expect,options={}) {add(`MCP-${id}-${variant}`,'mcp',variant,'tool',{tool:`debug_hub.${name}`,args,expect,seed:seed(),...options});}
const exact=value=>({equals:{returned:value}});
const subset=value=>({subset:value});
const error=text=>exact({error:text});

tool('01','normal','list_traces',{},exact([trace]));
tool('01','boundary','list_traces',{limit:0},exact([]));
tool('01','failure','list_traces',{}, {throwsContains:'synthetic EACCES'}, {faults:[{op:'readdir',file:'traces',code:'EACCES'}],mode:'pure-source-and-admitted-Go-IO-seam'});
tool('02','normal','get_trace',{traceId:'t'},exact(trace));
tool('02','boundary','get_trace',{traceId:'missing'},exact(null));
tool('02','failure','get_trace',{traceId:'a..b'},{throws:'Invalid id: "a..b" contains path traversal characters'});
tool('03','normal','search_logs',{keyword:'HELLO',limit:1},exact([log1]));
tool('03','boundary','search_logs',{limit:0},exact([]));
tool('03','failure','search_logs',{keyword:1},{throwsContains:'toLowerCase is not a function'});
tool('04','normal','get_stats',{},exact(stats));
tool('04','boundary','get_stats',{},exact(emptyStats),{seed:[]});
tool('04','failure','get_stats',{}, {throwsContains:"reading 'level'"}, {seed:[{file:'logs/x.jsonl',rows:[null]}]});
tool('05','normal','clear_logs',{olderThan:15},exact({success:true}),{after:[{kind:'store',method:'readLogs',args:[],expect:exact([log2])}]});
tool('05','boundary','clear_logs',{olderThan:0},exact({success:true}),{after:[{kind:'store',method:'readLogs',args:[],expect:exact([])},{kind:'store',method:'getSession',args:['s'],expect:exact(session)}]});
tool('05','failure','clear_logs',{}, {throwsContains:'synthetic EACCES'}, {faults:[{op:'rm',file:'logs',code:'EACCES'}],mode:'pure-source-and-admitted-Go-IO-seam'});
tool('06','normal','start_session',{sessionId:'new',objective:'objective',tags:{raw:'kept'}},subset({returned:{sessionId:'new',objective:'objective',status:'active',startedAt:time,updatedAt:time,tags:{raw:'kept'}}}),{generated:['returned.startedAt','returned.updatedAt']});
tool('06','boundary','start_session',{sessionId:'s',objective:'replacement'},subset({returned:{sessionId:'s',objective:'replacement',status:'active',startedAt:time,updatedAt:time}}),{generated:['returned.startedAt','returned.updatedAt'],absent:['returned.raw']});
tool('06','failure','start_session',{objective:' '},error('Missing required argument: objective'));
tool('07','normal','record_event',{message:'note',payload:{raw:'\ud800'}},subset({returned:{eventId:'00000000-0000-4000-8000-000000000001',timestamp:time,kind:'note',level:'info',message:'note',payload:{raw:'\ud800'}}}),{generated:['returned.eventId','returned.timestamp']});
tool('07','boundary','record_event',{message:' spaced ',kind:'bad',level:'bad',trace:{custom:'raw'},source:{extra:true}},subset({returned:{kind:'note',level:'info',message:' spaced ',trace:{custom:'raw'},source:{extra:true}}}),{generated:['returned.eventId','returned.timestamp']});
tool('07','failure','record_event',{},error('Missing required argument: message'));
tool('08','normal','get_session',{sessionId:'s'},exact({session,events:[event],traces:[trace]}));
tool('08','boundary','get_session',{sessionId:'missing'},exact(null));
tool('08','failure','get_session',{},error('Missing required argument: sessionId'));
tool('09','normal','timeline',{sessionId:'s'}, {paths:{'returned.length':3,'returned.0.timestamp':10,'returned.1.timestamp':15,'returned.2.timestamp':20}});
tool('09','boundary','timeline',{limit:0},exact([]));
tool('09','failure','timeline',{}, {throwsContains:"reading 'timestamp'"}, {seed:[{file:'events/x.jsonl',rows:[null]}]});
tool('10','normal','health',{},subset({returned:{status:'ok',schemaVersion:'0.3.0',dataDir:'@DATA@',totalLogs:2,totalTraces:1,totalSessions:1,totalEvents:1,invalidEvents:0,latestLogTimestamp:20}}));
tool('10','boundary','health',{},subset({returned:{totalLogs:0,totalTraces:0,totalSessions:0,totalEvents:0,invalidEvents:0}}),{seed:[],absent:['returned.latestLogTimestamp']});
tool('10','failure','health',{}, {throwsContains:'synthetic EACCES'}, {faults:[{op:'readdir',file:'sessions',code:'EACCES'}],mode:'pure-source-and-admitted-Go-IO-seam'});
tool('11','normal','compact_context',{sessionId:'s'}, {paths:{'returned.session.sessionId':'s','returned.timeline.length':3,'returned.stats.totalLogs':2},keys:{returned:['session','stats','timeline','recentErrors']}});
tool('11','boundary','compact_context',{sessionId:'missing'},subset({returned:{stats,timeline:[],recentErrors:stats.recentErrors}}),{absent:['returned.session']});
tool('11','failure','compact_context',{}, {throwsContains:'synthetic EACCES'}, {faults:[{op:'readdir',file:'logs',code:'EACCES'}],mode:'pure-source-and-admitted-Go-IO-seam'});
tool('12','normal','instrument',{sessionId:'s',files:[{path:'@WORKSPACE@/b.ts',custom:'raw'}]},subset({returned:{sessionId:'s',marker:'DH:s',instrumentedAt:time,files:[instrument.files[0],{path:'@WORKSPACE@/b.ts',custom:'raw'}]}}),{generated:['returned.instrumentedAt']});
tool('12','boundary','instrument',{sessionId:'new',files:[{path:'@WORKSPACE@/b.ts'},{path:'@WORKSPACE@/b.ts',lineCount:2}]},{paths:{'returned.files.length':2}},{generated:['returned.instrumentedAt']});
tool('12','failure','instrument',{sessionId:'s',files:[]},error('Missing required argument: files (non-empty array)'));
tool('13','normal','list_instruments',{},exact([instrument]));
tool('13','boundary','list_instruments',{sessionId:'missing'},exact([]));
tool('13','failure','list_instruments',{}, {throwsContains:'synthetic EACCES'}, {faults:[{op:'readdir',file:'instruments',code:'EACCES'}],mode:'pure-source-and-admitted-Go-IO-seam'});
tool('14','normal','cleanup_instruments',{sessionId:'s'},exact({sessionId:'s',filesScanned:1,filesModified:1,linesRemoved:1,dryRun:false}),{expectedFile:{file:'@WORKSPACE@/a.ts',text:'keep\r\nend\r\n'}});
tool('14','boundary','cleanup_instruments',{sessionId:'s',dryRun:true},exact({sessionId:'s',filesScanned:1,filesModified:1,linesRemoved:1,dryRun:true}),{expectedFile:{file:'@WORKSPACE@/a.ts',text:'keep\r\n// DH:s\r\nend\r\n'}});
tool('14','failure','cleanup_instruments',{},error('Missing required argument: sessionId'));
tool('15','failure','other',{}, {throws:'Unknown tool: debug_hub.other'});
tool('16','boundary','get_trace',{traceId:' t '},exact(null));
tool('17','failure','instrument',{sessionId:'s',files:[null]},{throwsContains:"reading 'path'"});
tool('18','failure','get_trace',{},error('Missing required argument: traceId'));
tool('19','failure','instrument',{sessionId:'s',files:[{path:' '}]},error('Each file must have a non-empty path'));
tool('20','boundary','record_event',{message:'only',timestamp:2,eventId:'ignored'},subset({returned:{eventId:'00000000-0000-4000-8000-000000000001',timestamp:time}}),{generated:['returned.eventId','returned.timestamp']});
tool('21','boundary','search_logs',{level:'invalid',since:0},exact([log1,log2]));
tool('22','boundary','list_instruments',{sessionId:''},exact([instrument]));

function http(id,variant,method,url,body,status,text,extra={}) {add(`HTTP-${id}-${variant}`,'http',variant,'http',{method,url,body,expect:{status,...(text===undefined?{}:{body:text})},seed:seed(),sourceRefs:['file:packages/debug-hub/src/api.ts'],...extra});}
http('single','normal','POST','/api/logs/single',log1,200,'{"success":true}');
http('single','boundary','POST','/api/logs/single',{id:'x',timestamp:0,level:'debug',message:''},200,'{"success":true}');
http('single','failure','POST','/api/logs/single',{},400,'{"error":"Invalid log entry: missing or invalid id/timestamp/level/message"}');
http('batch','normal','POST','/api/logs',[log1,null,log2],200,'{"success":true,"count":2,"skipped":1}');
http('batch','boundary','POST','/api/logs',[],200,'{"success":true,"count":0,"skipped":0}');
http('batch','failure','POST','/api/logs',{},400,'{"error":"Invalid request: expected an array of log entries"}');
http('traces','normal','GET','/api/traces',undefined,200,JSON.stringify([trace]));
http('traces','boundary','GET','/api/traces?limit=1',undefined,404,'{"error":"Not found"}');
http('trace','normal','GET','/api/traces/t',undefined,200,JSON.stringify(trace));
http('trace','boundary','GET','/api/traces/t?x=1',undefined,404,'{"error":"Trace not found"}');
http('trace','failure','GET','/api/traces/missing',undefined,404,'{"error":"Trace not found"}');
http('search','normal','GET','/api/logs/search?keyword=HELLO&limit=1',undefined,200,JSON.stringify([log1]));
http('search','boundary','GET','/api/logs/searchSUFFIX?limit=0',undefined,200,'[]');
http('search','failure','GET','/api/logs/search?limit=NaN',undefined,200,'[]');
http('stats','normal','GET','/api/stats',undefined,200,JSON.stringify(stats));
http('stats','boundary','GET','/api/stats?x=1',undefined,404,'{"error":"Not found"}');
http('health','normal','GET','/api/health',undefined,200,undefined,{bodyPaths:{status:'ok',schemaVersion:'0.3.0',totalLogs:2}});
http('health','boundary','GET','/api/health?x=1',undefined,404,'{"error":"Not found"}');
http('delete','normal','DELETE','/api/logs',undefined,200,'{"success":true}');
http('delete','boundary','DELETE','/api/logs?x=1',undefined,404,'{"error":"Not found"}');
http('json','failure','POST','/api/logs/single','{',500,undefined,{bodyContains:"Expected property name or '}' in JSON at position 1"});
http('unknown','failure','GET','/missing',undefined,404,'{"error":"Not found"}');
http('method','failure','PUT','/api/stats',undefined,404,'{"error":"Not found"}');
http('root','normal','GET','/',undefined,200,undefined,{asset:true});
http('index','boundary','GET','/index.html',undefined,200,undefined,{asset:true});
http('asset','failure','GET','/index.html?x=1',undefined,404,'{"error":"Not found"}');
http('repeat-query','boundary','GET','/api/logs/search?keyword=absent&keyword=HELLO&limit=1',undefined,200,JSON.stringify([log1]));
http('empty-query','boundary','GET','/api/logs/search?limit=&since=&level=invalid',undefined,200,JSON.stringify([log1,log2]));
http('negative-query','boundary','GET','/api/logs/search?limit=-1',undefined,200,'[]');
http('trace-traversal','failure','GET','/api/traces/a..b',undefined,500,JSON.stringify({error:'Invalid id: "a..b" contains path traversal characters'}));
http('query-single','boundary','POST','/api/logs/single?x=1',log1,404,'{"error":"Not found"}');

function narrow(id,variant,method,args,expect,extra={}) {add(`STORE-${id}-${variant}`,'store',variant,'store',{method,args,expect,seed:seed(),...extra});}
narrow('read','normal','readLogs',[],exact([log1,log2]));
narrow('read','boundary','readLogs',[1],exact([log1]));
narrow('read','failure','readLogs',[],{throwsContains:'synthetic EACCES'},{faults:[{op:'readFile',file:'logs/2026-01-02.jsonl',code:'EACCES'}]});
narrow('malformed','boundary','readLogs',[],exact([log1]),{seed:[{file:'logs/x.jsonl',text:'bad\n\n'+JSON.stringify(log1)+'\n'}]});
narrow('get-null','failure','getTrace',['bad'],exact(null),{seed:[{file:'traces/bad.json',text:'{'}]});
narrow('trace-names','boundary','listTraces',[1],exact([]),{seed:[{file:'traces/z.json',text:'{'},{file:'traces/a.json',value:trace}]});
narrow('event-counter','boundary','getHealth',[],{paths:{'returned.invalidEvents':2}},{seed:[{file:'events/x.jsonl',text:'bad\n'+JSON.stringify(event)+'\nbad\n'}],after:[{kind:'store',method:'getHealth',args:[],expect:{paths:{'returned.invalidEvents':4}}}]});
narrow('clear-orphan','boundary','clearLogs',[],exact(undefined),{seed:[{file:'traces/t.json',value:trace}],after:[{kind:'store',method:'getTrace',args:['t'],expect:exact(trace)}]});
narrow('json-unknown','normal','readLogs',[],exact([{id:'raw',unknown:{'1':'one','2':'two',a:['<>&','\ud800']}}]),{seed:[{file:'logs/x.jsonl',text:'{"id":"raw","unknown":{"2":"two","1":"one","a":["<>&","\\ud800"]}}\n'}]});
narrow('lazy','boundary','readLogs',[],exact([]),{seed:[],expectedStateCount:0});
narrow('event-file-bound','boundary','readEvents',[1],exact([event]),{seed:[{file:'events/x.jsonl',text:JSON.stringify(event)+'\nbad\n'}],after:[{kind:'store',method:'getHealth',args:[],expect:{paths:{'returned.invalidEvents':2}}}]});
narrow('session-timestamp','boundary','recordEvent',[{eventId:'later',timestamp:30,message:'advance',sessionId:'s'}],{paths:{'returned.timestamp':30}},{after:[{kind:'store',method:'getSession',args:['s'],expect:{paths:{'returned.updatedAt':30,'returned.raw.preserve':true}}}]});
narrow('missing-session','boundary','recordEvent',[{eventId:'orphan',timestamp:0,message:'kept',sessionId:'missing'}],{paths:{'returned.timestamp':0}},{after:[{kind:'store',method:'getSession',args:['missing'],expect:exact(null)}]});
narrow('first-wins','boundary','recordInstrument',['s',[{path:'@WORKSPACE@/a.ts',lineCount:999},{path:'@WORKSPACE@/b.ts'}]],{paths:{'returned.files.length':2,'returned.files.0.lineCount':1,'returned.files.0.raw':'first'}});
narrow('record-priority','boundary','cleanupInstruments',['s','@WORKSPACE@',false],exact({sessionId:'s',filesScanned:0,filesModified:0,linesRemoved:0,dryRun:false}),{seed:[{file:'instruments/s.json',value:instrument}],expectedCaptureCount:0});
narrow('cleanup-read','failure','cleanupInstruments',['s'],exact({sessionId:'s',filesScanned:1,filesModified:0,linesRemoved:0,dryRun:false}),{faults:[{op:'readFile',file:'../synthetic-debug-workspace/a.ts',code:'EACCES'}],mode:'narrow-fault-seam',seed:seed()});
narrow('cleanup-write','failure','cleanupInstruments',['s'],exact({sessionId:'s',filesScanned:1,filesModified:1,linesRemoved:1,dryRun:false}),{faults:[{op:'writeFile',file:'*',code:'EACCES'}]});

const additional=[
 ['WIRE-versions','wire','normal','Every supported version plus unknown negotiates the exact admitted SDK declaration; compare actual SDK wire to actual Go.'],
 ['WIRE-framing','wire','boundary','LF/CRLF/chunk splits; lone CR and incomplete final tail do not execute; malformed/blank frames do not synthesize RPC parse errors.'],
 ['WIRE-errors','wire','failure','Strict IDs/top-level and SDK schema phase/errors, ping/unknown method, unknown tool versus returned domain error; preserve data and JSON key order.'],
 ['WIRE-cancel','wire','boundary','In-flight cancel suppresses late response while accepted Store effects may complete; reused IDs follow SDK map behavior without Auth rejection.'],
 ['SSE-order','sse','normal','No initial frame/heartbeat; append then each data frame then ingest reply; exact source headers, content and batch order.'],
 ['SSE-disconnect','sse','failure','Closing one subscriber releases it; shutdown ends all owned streams; foreign clients/listeners remain untouched.'],
 ['STORE-date','clock','boundary','Local-date partition at midnight under non-UTC TZ; use exact Node clock port and admitted actual Go Store clock seam, not waiting for midnight.'],
 ['STORE-debounce','clock','boundary','No trace before 200 ms; reset on later log; materialize after deadline; retain span/tag/ordering/bounded read behavior.'],
 ['STORE-flush','clock','failure','Pending and running materializations settle on explicit flush; per-trace failure is swallowed, no extra event/session mutation.'],
 ['STORE-cross-language','cross-language','normal','TS-created raw files read by actual Go and Go-created files by exact TS; unknown fields, absent/null, UTF16, numeric ordering and file errors retained.'],
 ['STORE-concurrency','cross-language','boundary','Same-root writers and restart preserve source direct-write contract; assert only observed invariants, no lock/transaction durability invented.'],
 ['CLEANUP-argv','cleanup-authority','normal','Actual Go discovery port receives fixed program/options and one pattern/root operand; no shell or Node fallback.'],
 ['CLEANUP-bre','cleanup-authority','boundary','BRE candidate matching differs from literal line removal; prefix collisions and CRLF preserve source.'],
 ['CLEANUP-quotes','cleanup-authority','failure','Deterministic legacy unterminated quote maps to empty result without execution; balanced shell-shaped text remains data; inert capture only for hostile forms.'],
 ['CLEANUP-partial','cleanup-authority','boundary','Exit 2 with stdout retains paths; no-match/regex/launch/timeout/overflow failure distinctions and 1 MiB capture contract.'],
 ['CLEANUP-priority','cleanup-authority','boundary','Nonempty record with missing paths prevents discovery; later first-wins merge; read/write failures retain counter timing.'],
 ['LIFE-start','lifetime','normal','Real command initializes, appends HTTP, queries all tools, then closes owned resources; startup diagnostics remain stderr.'],
 ['LIFE-occupied','lifetime','boundary','Two real independent Stores at one occupied port; second MCP works, first HTTP listener/data stay untouched.'],
 ['LIFE-eof','lifetime','boundary','Go EOF closes owned HTTP/SSE, settles writes/traces/children, discards partial frame, exits 0; source CLI EOF difference explicitly projected.'],
 ['LIFE-signals','lifetime','failure','Delivered SIGINT/SIGTERM cleanup and 130/143 where supported; Windows delivery differences are recorded, not silently passed.'],
 ['LIFE-startup-fail','lifetime','failure','Non-EADDRINUSE listen error/post-bind failure unwinds owned listener/timers/children and exits source-compatible failure.'],
 ['LIFE-write-fail','lifetime','failure','Broken stdout, active SSE and in-flight cleanup/write do not leave owned resources or mutate foreign listener/session status.'],
 ['LIFE-cwd','lifetime','boundary','Resident process does not pin replaceable install tree; relative target semantics preserve original invocation CWD.'],
 ['PACKAGE-launch','package','normal','Existing launcher/bin selects accepted native hash/service, forwards exact port/unknown args, with no backend Node fallback.'],
 ['PACKAGE-missing','package','failure','Missing/mismatched/incomplete native capability fails honestly; never delegates server business to Node.'],
 ['PACKAGE-asset','package','boundary','Serve exact static HTML/JS bytes; preserve caller-language snippet/SDK envelope contracts and explicit package embedding export obligation.'],
];
for(const [id,family,variant,assertion]of additional)add(id,family,variant,family,{assertion,seed:seed(),expectationSource:'admitted source/design plus parent authority boundary; no native result inferred',mode:family==='clock'||family==='cleanup-authority'?'pure-source-and-admitted-actual-Go-narrow-seam':'admitted-runtime'});
export const catalog=cases;
const familyRefs={
  wire:['file:packages/debug-hub/src/server.ts:44-71','artifact:.aios/planning/go-native/debug-native-design-api.md'],
  sse:['file:packages/debug-hub/src/api.ts:142-177','file:packages/debug-hub/src/api.ts:201-219'],
  clock:['file:packages/debug-hub/src/storage.ts:55-175'],
  'cross-language':['file:packages/debug-hub/src/storage.ts','file:packages/debug-hub/src/types.ts','artifact:.aios/planning/go-native/debug-native-design-store.md'],
  'cleanup-authority':['file:packages/debug-hub/src/storage.ts:500-600','artifact:.aios/planning/go-native/debug-native-parent-design-admission.json','artifact:.aios/planning/go-native/debug-native-design-cleanup-authority-addendum.md'],
  lifetime:['file:packages/debug-hub/src/server.ts:21-78','artifact:.aios/planning/go-native/debug-native-design-lifetime.md'],
  package:['file:packages/debug-hub/src/cli.ts:1-16','file:packages/debug-hub/src/server.ts:81-86','file:packages/debug-hub/package.json','artifact:.aios/planning/go-native/debug-native-design-admission.json'],
};
export function inventory() {return {schemaVersion:1,kind:'debug-native.acceptance-inventory.v1',activationId:'bd2ec04e-8424-47e6-9b1a-88089cc2d1ce',cases:catalog.map(item=>({...item,sourceRefs:familyRefs[item.family]||item.sourceRefs})),contractClasses:['normal','boundary','failure'],completeMappingRef:'artifact:.aios/planning/go-native/debug-native-test-mapping.md',runtimeStatus:'NOT_RUN_PARENT_ADMISSION_REQUIRED',normalization:'Only explicitly listed generated UUID/time fields and owned data-root identity may be normalized after independent shape/range validation. Never normalize error codes, key order, unknown metadata or mismatched tool/schema/array contents.'};}
