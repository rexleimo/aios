// The legacy fallback remains observable through its real public builder and
// formatter. Whole migrations separately require an authenticated Auth artifact.
import {buildShellMcpServer} from '../../../../../../../lib/tooling/components/browser/mcp/mcp-server-builders.mjs';
import {toOpencodeLocalEntry} from '../../../../../../../lib/tooling/components/browser/mcp/formats/mcp-opencode.mjs';
import {planServerEdits} from '../../../../../../../lib/clients/mcp/server-writer.mjs';

export function planFallbackDialect(root,filePath,format){
  const shell=buildShellMcpServer(root);
  const entry=format==='json'?toOpencodeLocalEntry(shell):{
    type:shell.type,command:shell.command,args:shell.args,
    startup_timeout_sec:shell.startupTimeoutSec,env:shell.env,
  };
  return planServerEdits({filePath,
    shape:{format,entryPath:format==='json'?'mcp':'mcp_servers',allowedFields:null,createIfMissing:true},
    edits:[{action:'upsert',serverName:'aios-shell',entry}],
  });
}
