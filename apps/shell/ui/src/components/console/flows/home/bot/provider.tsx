'use client';

import {createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode} from 'react';
import { t as tr } from '../../../../../i18n/t.mjs';
import { busy, emptyDesk, emptyDraft, last, listWaiting, pending, problem, type Desk, type Dispatch, type Draft,
  type Sheet, type Tab, type Thread, type Turn } from './state';

async function request<T>(workspace:string, command:Dispatch, signal?:AbortSignal):Promise<T> {
  const response=await fetch('/api/sessions/bot',{method:'POST',cache:'no-store',signal,
    headers:{'content-type':'application/json','x-aios-desk':'1'},body:JSON.stringify({...command,workspace})});
  if (response.status===403) throw new Error('session-expired');
  const result=await response.json();
  if(!response.ok) throw new Error(result.error || 'desk-unavailable');
  return result;
}

type Local = { selected?:string; drafts:Record<string,Draft>; worker:string; model:string };
type Props = {workspace:string; storageId:string; active:boolean; activity:boolean; navigate:(view:string,sub?:string)=>void};
const fresh = ():Local=>({drafts:{},worker:'',model:'default'});

function useDesk({workspace,storageId,active,activity,navigate}:Props) {
  const storage='aios:desk:v1:'+storageId;
  const [desk,setDesk]=useState<Desk>(emptyDesk);
  const [local,save]=useState<Local>(fresh);
  const [loaded,load]=useState(false);
  const [online,connect]=useState(false);
  const [error,report]=useState('');
  const [offline,showOffline]=useState('');
  const [temporary,warn]=useState(false);
  const [sheet,show]=useState<Sheet|null>(null);
  const [tab,setTab]=useState<Tab>('track');
  const [detailId,focus]=useState('');
  const [inspector,expand]=useState(false);
  const [submitting,mark]=useState(false);
  const [note,notify]=useState('');
  const [version,bump]=useState(0);
  const generation=useRef(0);
  const inFlight=useRef(false);
  const alive=useRef(true);
  const selected=local.selected===undefined?desk.threads[0]?.id:local.selected;
  const current:Thread = desk.threads.find(t=>t.id===selected) ?? {id:'',title:tr('bot.newChat'),turns:[]};
  const draft=local.drafts[current.id] || emptyDraft();
  const run=last(current);
  const detail=current.turns.find(t=>t.id===detailId) || run;
  const moving=desk.threads.some(t=>t.turns.some(r=>busy(r.status)));
  const waiting=listWaiting(desk);
  const refresh=useCallback(()=>bump(n=>n+1),[]);
  useEffect(()=>{
    alive.current=true;
    try {
      const value=localStorage.getItem(storage);
      if(value) {
        const saved=JSON.parse(value);
        if(saved && typeof saved.drafts==='object' && saved.drafts) save({...fresh(),...saved});
      }
    } catch {warn(true);}
    const wide=matchMedia('(min-width:1120px)');
    const resize=()=>expand(wide.matches);
    resize();
    wide.addEventListener('change',resize);
    load(true);
    return ()=>{alive.current=false;wide.removeEventListener('change',resize);};
  },[storage]);
  useEffect(()=>{
    if(!loaded) return;
    try { localStorage.setItem(storage,JSON.stringify(local)); } catch {warn(true);}
  },[storage,local,loaded]);
  useEffect(()=>{
    // Other management pages must never wake a project worker or poll its inbox.
    if (!loaded || (!active && !activity)) return;
    let cancelled=false;
    let timer=0;
    const controller=new AbortController();
    async function poll(){
      const start=generation.current;
      if(!inFlight.current) {
        try {
          const next=await request<Desk>(workspace,{action:'state'},controller.signal);
          if(!cancelled && generation.current===start) {
            setDesk(next);connect(true);showOffline('');
          }
        } catch (e) {
          if(!cancelled && generation.current===start) {
            connect(false);showOffline(problem((e as Error).message));
          }
        }
      }
      if(!cancelled) timer=window.setTimeout(poll,moving?1000:5000);
    }
    void poll();
    window.addEventListener('focus',refresh);
    return ()=>{cancelled=true;controller.abort();clearTimeout(timer);window.removeEventListener('focus',refresh);};
  },[workspace,moving,version,loaded,active,activity,refresh]);
  useEffect(()=>{
    if (!active) show(null);
    if(!active||sheet||!inspector) return;
    function escape(e:KeyboardEvent){if(e.key==='Escape')expand(false);}
    window.addEventListener('keydown',escape);
    return ()=>window.removeEventListener('keydown',escape);
  },[active,sheet,inspector]);
  useEffect(()=>{
    if(!note) return;
    const timer=window.setTimeout(()=>notify(''),3000);
    return ()=>clearTimeout(timer);
  },[note]);

  function go(view:string, sub?:string) {show(null);navigate(view,sub);}
  function inspect(to:Tab,id='') {focus(id);setTab(to);expand(true);}
  function choose(id:string) {
    save(prev=>({...prev,selected:id}));
    show(null);focus('');setTab('track');report('');
    expand(!!id && window.matchMedia('(min-width:1120px)').matches);
  }
  function pick(thread:Thread){choose(thread.id);}
  function create(){ choose('');requestAnimationFrame(()=>document.getElementById('bot-draft')?.focus()); }
  function edit(fields:Partial<Draft>) {
    const id=current.id;
    save(prev=>({...prev,drafts:{...prev.drafts,[id]:{...(prev.drafts[id] || emptyDraft()),...fields}}}));
  }
  async function mutate(command:Dispatch) {
    if (inFlight.current) return;
    inFlight.current=true;
    generation.current++;
    report('');mark(true);
    try {
      const next=await request<Desk>(workspace,command);
      if (!alive.current) return;
      setDesk(next);connect(true);showOffline('');
      return next;
    } catch(e) {
      report(problem((e as Error).message));
      refresh();
    } finally {
      inFlight.current=false;
      mark(false);
    }
  }
  const worker=desk.workers.find(w=>w.admitted&&(!local.worker||local.worker===w.id));
  const model=worker?.id==='claude' && desk.models.includes(local.model)?local.model:'default';
  async function submit(overrides?:Partial<Draft>&{workerId?:string;model?:string}) {
    if(pending(run)) return;
    const message=overrides?{...emptyDraft(),...overrides}:draft;
    const text=message.text.trim();
    if (!text) return;
    const plugin=desk.plugins.find(p=>p.id===message.plugin);
    const target=overrides?.workerId || worker?.id;
    const next=await mutate({action:'send',threadId:current.id||undefined,...message,text,
      accelerationOverride:message.accelerationOverride || 'inherit',
      model:target==='claude'?(overrides?.model ?? model):'default',workerId:target,sha256:plugin?.sha256});
    if (!next?.selected) return;
    save(prev=>{
      const drafts={...prev.drafts};
      if(!overrides) delete drafts[current.id];
      return {...prev,selected:next.selected,drafts};
    });
    show(null);focus('');setTab('track');
    expand(message.mode==='task' && window.matchMedia('(min-width:1120px)').matches);
  }
  async function act(turn:Turn,action:string,fields:Record<string,unknown>={}) {
    const next=await mutate({action,threadId:current.id,runId:turn.id,...fields});
    if(next){
      show(null);
      if(action==='apply') notify(tr('bot.applied'));
      if(action==='approve') setTab('log');
      if(action==='interrupt') inspect('track',turn.id);
    }
  }
  const files=useCallback(async (query:string,signal:AbortSignal)=>
    (await request<{files:string[]}>(workspace,{action:'files',query},signal)).files,[workspace]);
  return {desk,current,run,detail,waiting,local,save,worker,model,draft,edit,mutate,submit,act,create,
    pick,go,show,sheet,inspector,expand,inspect,setTab,tab,files,online,submitting,temporary,offline,
    error,report,note,notify,refresh};
}
const Context=createContext<ReturnType<typeof useDesk>|null>(null);
export function useBot(){
  const value=useContext(Context);
  if(!value) throw new Error('BotProvider required');
  return value;
}
export function BotProvider({children,...props}:Props&{children:ReactNode}){
  const value=useDesk(props);
  return <Context.Provider value={value}>{children}</Context.Provider>;
}
