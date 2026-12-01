import fs from 'node:fs';
import path from 'node:path';

// Explicit synthetic state. No inherited target/config/loader/model/credential settings.
export function isolatedEnvironment(directory,workspace){
 const home=path.join(directory,'home'),tmp=path.join(directory,'tmp'),emptyPath=path.join(directory,'no-node-on-path');
 for(const item of [home,tmp,emptyPath])fs.mkdirSync(item,{recursive:true});
 const env={HOME:home,USERPROFILE:home,HOMEDRIVE:path.parse(home).root.slice(0,2),HOMEPATH:home.slice(2),
  APPDATA:path.join(home,'AppData/Roaming'),LOCALAPPDATA:path.join(home,'AppData/Local'),
  XDG_CONFIG_HOME:path.join(home,'config'),XDG_STATE_HOME:path.join(home,'state'),XDG_CACHE_HOME:path.join(home,'cache'),
  TEMP:tmp,TMP:tmp,TMPDIR:tmp,PATH:emptyPath,AIOS_PROJECT_ROOT:workspace,AIOS_WORKSPACE_ROOT:workspace,
  AIOS_HOME:path.join(home,'.aios'),AIOS_STATE_ROOT:path.join(home,'state/aios'),REXCIL_HOME:path.join(home,'.rexcil'),
  CI:'1',NO_COLOR:'1',TERM:'dumb',GOTELEMETRY:'off'};
 for(const name of ['SystemRoot','WINDIR','ComSpec'])if(process.env[name])env[name]=process.env[name];
 return env;
}
