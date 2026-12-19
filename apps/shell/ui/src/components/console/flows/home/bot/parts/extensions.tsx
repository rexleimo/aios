import { t as tr } from '../../../../../../i18n/t.mjs';
import { useState } from 'react';
import { AlarmClock, Boxes, Plus, Trash2 } from 'lucide-react';
import { useBot } from '../provider';
import { pending, type Plugin } from '../state';
import { Btn, IconBtn, input, muted } from './ui';

function due(time:string) {
  const [hour,minute]=time.split(':').map(Number);
  const date=new Date();
  date.setHours(hour,minute,0,0);
  if(date.getTime()<=Date.now())date.setDate(date.getDate()+1);
  return date.toISOString();
}

export function Automations(){
  const {desk,mutate,submitting}=useBot();
  const [text,write]=useState('');
  const [time,change]=useState('09:00');
  const [repeat,setRepeat]=useState('once');
  return <div className="space-y-4">
    <form className="space-y-3" onSubmit={async e=>{
      e.preventDefault();
      if(await mutate({action:'remind',text,dueAt:due(time),repeat})) write('');
    }}>
      <input aria-label={tr('bot.reminder')} className={input} value={text} placeholder={tr('bot.reminderHint')} required maxLength={160} onChange={e=>write(e.target.value)}/>
      <div className="flex flex-wrap gap-2">
        <select aria-label={tr('bot.repeat')} className="border border-rex-border px-2 text-sm" value={repeat} onChange={e=>setRepeat(e.target.value)}>
          <option value="daily">{tr('bot.daily')}</option><option value="once">{tr('bot.once')}</option>
        </select>
        <input aria-label={tr('bot.time')} type="time" value={time} onChange={e=>change(e.target.value)} className="min-w-0 border border-rex-border px-2" required/>
        <Btn type="submit" tone="primary" disabled={!text.trim()||submitting}><Plus size={15}/>{tr('bot.createReminder')}</Btn>
      </div>
      {time && <p className={muted}>{tr('bot.nextDue')} · {new Date(due(time)).toLocaleString()}</p>}
    </form>
    {desk.schedules.map(item=><div key={item.id} className="space-y-2 border-t border-rex-border/20 pt-3">
      <div className="flex items-center gap-2"><AlarmClock size={16}/><strong className="min-w-0 flex-1 break-words">{item.title}</strong>
        <IconBtn label={tr('bot.delete')+' '+item.title} onClick={()=>mutate({action:'removeReminder',id:item.id})}><Trash2 size={14}/></IconBtn></div>
      <div className="flex flex-wrap items-center gap-2">
        <span className={muted+' mr-auto'}>{tr('bot.'+item.repeat)} · {new Date(item.dueAt).toLocaleString()} · {tr(item.enabled?'bot.enabled':'bot.disabled')}</span>
        <Btn tone="plain" onClick={()=>mutate({action:'toggle',id:item.id,enabled:!item.enabled,
          dueAt:item.enabled?undefined:due(new Date(item.dueAt).toTimeString().slice(0,5))})}>{tr(item.enabled?'bot.pause':'bot.enable')}</Btn>
      </div>
      {item.lastFiredAt&&<p className={muted}>{tr('bot.lastTrigger')} {new Date(item.lastFiredAt).toLocaleString()}</p>}
    </div>)}
    {!desk.schedules.length && <p className={muted}>{tr('bot.noReminders')}</p>}
  </div>;
}

function Permissions({plugin:p}:{plugin:Plugin}){
  return <div className="space-y-1 bg-rex-panel p-3">
    <b>{p.id} · {p.runtime}</b>
    <p className="font-rex-mono text-xs break-all">SHA-256 · {p.sha256}</p>
    <p className={muted}>{tr('bot.grants')} · {p.permissions?.join(', ')||'—'}</p>
    {p.warning&&<p className="text-xs text-rex-danger">{tr('bot.nodeWarning')}</p>}
  </div>;
}
export function Plugins(){
  const {desk,mutate,edit,show,go,run,report}=useBot();
  const [bundle,setBundle]=useState('');
  const [preview,select]=useState<Plugin>();
  const [remove,confirm]=useState('');
  return <div className="space-y-3">
    <input type="file" aria-label={tr('bot.choosePlugin')} accept=".json,.aios,application/json" className={muted+' max-w-full'} onChange={async e=>{
      const file=e.target.files?.[0];select(undefined);
      if(!file)return;
      if(file.size>1024*1024)return report(tr('bot.maxBundle'));
      const text=await file.text();
      const state=await mutate({action:'inspectPlugin',bundle:text});
      if(state?.inspected){setBundle(text);select(state.inspected);}
    }}/>
    {preview&&<><Permissions plugin={preview}/>
      <Btn tone="primary" onClick={async()=>{if(await mutate({action:'installPlugin',bundle,sha256:preview.sha256})){select(undefined);setBundle('');}}}>{tr('bot.grant')}</Btn>
      <Btn onClick={()=>select(undefined)}>{tr('bot.cancel')}</Btn></>}
    {desk.plugins.map(p=><div key={p.id} className="space-y-2 border-t border-rex-border/20 py-2">
      <div className="flex items-center gap-2"><Boxes size={16}/><strong>{p.id}</strong><span className={muted}>{p.runtime}</span></div>
      {p.error?<p>{p.error}</p>:<>
        <details><summary className="cursor-pointer text-xs">{tr('bot.viewPermissions')}</summary><Permissions plugin={p}/></details>
        <Btn tone="plain" disabled={pending(run)} onClick={()=>{edit({mode:'plugin',plugin:p.id,files:[],noteId:undefined});show(null);}}>{tr('bot.useInChat')}</Btn>
        {remove===p.id?<><Btn tone="dark" onClick={()=>mutate({action:'removePlugin',id:p.id,sha256:p.sha256})}>{tr('bot.confirmRemove')}</Btn>
          <Btn onClick={()=>confirm('')}>{tr('bot.cancel')}</Btn></>:<Btn onClick={()=>confirm(p.id)}>{tr('bot.uninstall')}</Btn>}
      </>}
    </div>)}
    <Btn onClick={()=>go('mcp')}>{tr('bot.resources')}</Btn>
  </div>;
}

export function Memory(){
  const {desk,mutate,go}=useBot();
  const [draft,write]=useState('');
  return <>
    <form className="mb-4 flex gap-2" onSubmit={async e=>{
      e.preventDefault();
      if(await mutate({action:'remember',text:draft}))write('');
    }}>
      <input aria-label={tr('bot.newNote')} placeholder={tr('bot.noteHint')} maxLength={4000} className={input} value={draft} onChange={e=>write(e.target.value)}/>
      <Btn type="submit" tone="primary" className="shrink-0" disabled={!draft.trim()}>{tr('bot.remember')}</Btn>
    </form>
    {desk.notes.map(note=><div key={note.id} className="flex items-center gap-2 border-b border-rex-border/20 py-3">
      <p className="min-w-0 flex-1 text-sm break-words">{note.content}</p>
      <IconBtn label={tr('bot.forget')+' '+note.content.slice(0,20)} onClick={()=>mutate({action:'forget',id:note.id})}><Trash2 size={14}/></IconBtn>
    </div>)}
    <Btn className="mt-3" onClick={()=>go('memory')}>{tr('bot.projectNotes')}</Btn>
  </>;
}
