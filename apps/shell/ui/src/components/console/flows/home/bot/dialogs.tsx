'use client';
import { t as tr } from '../../../../../i18n/t.mjs';
import {useEffect,useState} from 'react';
import { ArrowUpRight, Check, ChevronRight, Inbox } from 'lucide-react';
import { Modal } from '../../../console-ui';
import { useBot } from './provider';
import { SessionActions } from './rail';
import { busy, canApply, pending, problem, type Sheet, workerName } from './state';
import { Automations, Memory, Plugins } from './parts/extensions';
import { Btn, Status, input, muted } from './parts/ui';
import { Diff } from './inspector';

const labels:Record<Sheet,[string,string]>={
  sessions:['sessions','switchHint'],inbox:['inbox','inboxHint'],clock:['schedules','schedulesHint'],
  plugins:['plugins','pluginsHint'],handoff:['takeControl','takeHint'],memory:['assistantMemory','memoryHint'],
  guide:['guide','guideHint'],context:['attach','attachHint'],rename:['renameChat','renameHint'],
  remove:['removeTitle','removeHint'],apply:['reviewApply','applyHint'],about:['connection','aboutHint'],
};

function Rename(){
  const {current,show,mutate}=useBot();
  const [name,type]=useState(current.title);
  return <form onSubmit={async e=>{
    e.preventDefault();
    if(name.trim()&&await mutate({action:'rename',threadId:current.id,title:name}))show(null);
  }} className="flex gap-3">
    <input className={input} aria-label={tr('bot.title')} maxLength={90} value={name} onChange={e=>type(e.target.value)}/>
    <Btn tone="primary" type="submit" className="shrink-0" disabled={!name.trim()}>{tr('bot.save')}</Btn></form>;
}
function Context(){
  const {files,desk,show,draft,edit}=useBot();
  const [query,search]=useState('');
  const [available,set]=useState<string[]>([]);
  const [message,info]=useState('');
  useEffect(()=>{
    const abort=new AbortController();
    const timer=setTimeout(async()=>{
      try {
        const paths=await files(query,abort.signal);
        if(!abort.signal.aborted){set(paths);info(paths.length?'':tr('bot.noFiles'));}
      } catch(e){if(!abort.signal.aborted)info(problem((e as Error).message));}
    },200);
    return ()=>{clearTimeout(timer);abort.abort();};
  },[files,query]);
  return <div className="space-y-3">
    <input className={input} aria-label={tr('bot.searchFiles')} value={query} placeholder={tr('bot.searchFiles')} onChange={e=>search(e.target.value)}/>
    {message&&<p className={muted}>{message}</p>}
    <div className="max-h-[36dvh] overflow-y-auto">
      {available.map(file=>{
        const checked=draft.files.includes(file);
        return <label key={file} className="flex cursor-pointer items-center gap-2 border-b border-rex-border/15 px-1 py-2 hover:bg-rex-panel">
          <input type="checkbox" checked={checked} disabled={!checked&&draft.files.length>=8}
            onChange={()=>edit({files:checked?draft.files.filter(f=>f!==file):[...draft.files,file]})}/>
          <span className="font-rex-mono text-xs break-all">{file}</span>
        </label>;
      })}
    </div>
    <select className={input} aria-label={tr('bot.memory')} value={draft.noteId||''} onChange={e=>edit({noteId:e.target.value||undefined})}>
      <option value="">{tr('bot.noNote')}</option>
      {desk.notes.map(n=><option key={n.id} value={n.id}>{n.content.slice(0,70)}</option>)}
    </select>
    <div className="flex items-center gap-2"><Btn onClick={()=>show('memory')}>{tr('bot.manageMemory')}</Btn>
      <Btn className="ml-auto" tone="primary" onClick={()=>show(null)}><Check size={14}/>{tr('bot.attachDone')} · {draft.files.length}/8</Btn></div>
  </div>;
}
export function Dialogs({guide}:{guide:React.ReactNode}){
  const {desk,current,waiting,show,sheet,act,go,pick,run,detail,create,mutate,error,submitting,online}=useBot();
  if(!sheet)return null;
  const [title,description]=labels[sheet];
  return <Modal key={sheet} open title={tr('bot.'+title)} description={tr('bot.'+description)}
    onOpenChange={open=>!open&&show(null)} wide={sheet==='guide'||sheet==='apply'}>
    {error && <p role="alert" className="mb-2 text-sm text-rex-danger">{error}</p>}
    {sheet==='sessions'&&<SessionActions/>}
    {sheet==='guide'&&guide}
    {sheet==='rename'&&<Rename/>}
    {sheet==='clock'&&<Automations/>}
    {sheet==='plugins'&&<Plugins/>}
    {sheet==='memory'&&<Memory/>}
    {sheet==='context'&&<Context/>}
    {sheet==='inbox'&&<>
      {!waiting.length&&<div className="flex items-center gap-3 py-6"><Inbox size={22}/>{tr('bot.empty')}</div>}
      {waiting.map(({thread,item})=>thread?<button key={thread.id} onClick={()=>pick(thread)}
        className="flex w-full cursor-pointer items-center gap-3 border-b border-rex-border/25 py-4 text-left hover:bg-rex-panel">
        <span className="min-w-0 flex-1 truncate font-semibold">{thread.title}</span><Status stage={thread.turns.find(t=>t.status==='needs_you')?.status||'failed'}/><ChevronRight size={16}/></button>:
        <div key={item.id} className="space-y-1 border-b border-rex-border/20 py-3"><b>{item.title}</b>
          <p className={muted}>{item.body} · {new Date(item.createdAt).toLocaleString()}</p>
          <Btn onClick={()=>mutate({action:'read',id:item.id})}>{tr('bot.markRead')}</Btn></div>)}
    </>}
    {sheet==='apply'&&detail&&<>
      <div className="mb-4 max-h-[48dvh] overflow-auto"><Diff turn={detail}/></div>
      <Btn tone="primary" disabled={submitting||!canApply(detail)} onClick={()=>act(detail,'apply',{digest:detail.digest})}>{tr('bot.confirmApply')}</Btn>
      <Btn onClick={()=>show(null)}>{tr('bot.cancel')}</Btn>
    </>}
    {sheet==='handoff'&&detail&&<div className="space-y-4">
      <p>{current.title}</p><code className="block bg-rex-panel p-3 text-xs break-all select-all">{detail.workspace||detail.id}</code>
      {busy(detail.status)&&detail.check?.status!=='executing'&&<Btn tone="primary" onClick={()=>act(detail,'interrupt')}>{tr('bot.interrupt')}</Btn>}
      {detail.workspace&&<Btn tone="plain" onClick={async()=>{await navigator.clipboard.writeText(detail.workspace!);show(null);}}>{tr('bot.copyPath')}</Btn>}
      <Btn onClick={()=>show(null)}>{tr('bot.close')}</Btn>
    </div>}
    {sheet==='about'&&<div className="space-y-4">
      <b>{tr(online?'bot.connected':'bot.offline')}</b>
      {desk.workers.map(w=><div key={w.id} className="text-sm">{workerName(w.id)} · {w.admitted?tr('bot.available'):w.reason}</div>)}
      <p className="text-sm leading-6">{tr('bot.aboutBody')}</p>
      <div className="flex flex-wrap gap-2">
        <Btn tone="plain" onClick={()=>show('guide')}>{tr('bot.guide')}</Btn>
        <Btn tone="plain" onClick={()=>go('routing')}>{tr('bot.routing')}<ArrowUpRight size={14}/></Btn>
      </div>
    </div>}
    {sheet==='remove'&&<>
      <Btn tone="dark" disabled={pending(run)||submitting} onClick={async()=>{
        if(await mutate({action:'archive',threadId:current.id})) create();
      }}>{tr('bot.archive')}</Btn>
      <Btn onClick={()=>show(null)}>{tr('bot.cancel')}</Btn>
    </>}
  </Modal>;
}
