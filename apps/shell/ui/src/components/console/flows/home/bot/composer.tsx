'use client';
import { t as tr } from '../../../../../i18n/t.mjs';
import { ArrowUp, BotMessageSquare, ChevronDown, Paperclip, Plus, Settings2, Sparkles, X } from 'lucide-react';
import { useBot } from './provider';
import { modelName, pending, workerName, type AccelerationOverride, type Mode } from './state';
import { Btn, IconBtn, focus, yellow } from './parts/ui';

export function Composer() {
  const {draft, run, desk, local, save, edit, submit, show, worker, model, online, submitting, error, offline,
    report,refresh,go,mutate} = useBot();
  const plugin = draft.mode === 'plugin';
  const pinned = pending(run);
  const canSend = online && !submitting && !pinned && !!draft.text.trim() &&
    (plugin ? desk.plugins.some(p=>p.id===draft.plugin) : !!worker);
  const hint = pinned ? tr('bot.pendingHint') : draft.mode==='task'?tr('bot.taskHint'):plugin?tr('bot.pluginInput'):tr('bot.draftHint');
  const note=desk.notes.find(n=>n.id===draft.noteId);
  const accelerationWorkers=desk.workers.filter(item=>item.admitted&&item.source==='config');
  const accelerationValue=desk.acceleration.enabled?desk.acceleration.mode:'off';
  const accelerationWorker=desk.acceleration.workerId || accelerationWorkers[0]?.id || '';
  const setAcceleration=(value:string)=>{
    if(value==='off') {
      void mutate({action:'setAcceleration',policy:{...desk.acceleration,enabled:false}});
      return;
    }
    if(!accelerationWorker) return;
    void mutate({action:'setAcceleration',policy:{enabled:true,profileId:accelerationWorker,workerId:accelerationWorker,mode:value,scope:'project'}});
  };
  return <div className="mx-auto w-full max-w-[810px] shrink-0 px-4 pt-2 sm:px-7 lg:px-9">
    {(error||offline) && <div role="alert" className="mb-2 flex items-center gap-2 text-xs text-rex-danger">
      <span className="min-w-0 flex-1 break-words">{error||offline}</span>
      {offline?<Btn onClick={refresh}>{tr('bot.reconnect')}</Btn>:<IconBtn label={tr('bot.close')} onClick={()=>report('')}><X size={15}/></IconBtn>}
    </div>}
    {online && !worker && !plugin && <Btn onClick={()=>go('tools')}>{tr('bot.noWorker')}</Btn>}
    <form onSubmit={e=>{e.preventDefault();if(canSend) void submit();}}
      className="border-2 border-rex-border bg-rex-bg shadow-[3px_3px_0_var(--color-rex-border)] focus-within:shadow-[3px_3px_0_var(--rw-accent,#ffd43b)]">
      <div className="flex max-h-20 flex-wrap gap-1 overflow-y-auto px-2 empty:hidden">
        {draft.files.map(file=><Btn key={file} className="mt-1 max-w-full bg-rex-panel" onClick={()=>edit({files:draft.files.filter(f=>f!==file)})}>
          <Paperclip size={13}/><span className="truncate">{file}</span><X size={12}/></Btn>)}
        {note && <Btn className="mt-1 max-w-full bg-rex-panel" onClick={()=>edit({noteId:undefined})}><span className="truncate">{note.content}</span><X size={12}/></Btn>}
        {plugin && <Btn onClick={()=>edit({mode:'chat',plugin:undefined})}>{draft.plugin}<X size={12}/></Btn>}
      </div>
      <textarea aria-label={tr('bot.message')} id="bot-draft" maxLength={24000} rows={2}
        value={draft.text} disabled={submitting} onChange={e=>edit({text:e.target.value})}
        onKeyDown={e=>{if(e.key==='Enter'&&!e.shiftKey&&!e.nativeEvent.isComposing){e.preventDefault();if(canSend) void submit();}}}
        placeholder={hint} className="block h-[clamp(38px,calc(12dvh-34px),72px)] w-full resize-none px-4 pt-2.5 pb-1 text-[14px] leading-5 outline-none placeholder:text-rex-text-muted/75" />
      <div className="flex flex-wrap items-center gap-1 px-2 pb-2">
        <IconBtn label={tr('bot.attach')} disabled={!online||plugin} onClick={()=>show('context')}><Plus size={18}/></IconBtn>
        <label className="relative flex items-center gap-1 px-1.5 py-1 text-xs font-semibold focus-within:outline">
          <BotMessageSquare size={15}/>{tr('bot.'+draft.mode)}<ChevronDown size={12}/>
          <select aria-label={tr('bot.mode')} className="absolute inset-0 w-full cursor-pointer opacity-0" value={draft.mode}
            onChange={e=>{const mode=e.target.value as Mode; if(mode==='plugin')return show('plugins');edit({mode,plugin:undefined});}}>
            {['chat','task','plugin'].map(key=><option key={key} value={key}>{tr('bot.'+key)}</option>)}
          </select>
        </label>
        {!plugin && <>
          <label className="relative flex items-center gap-1 px-1 py-1 text-xs text-rex-text-muted focus-within:outline">
            <Settings2 size={14}/>{local.worker?workerName(local.worker):tr('bot.auto')}<ChevronDown size={12}/>
            <select aria-label={tr('bot.worker')} value={local.worker} className="absolute inset-0 w-full cursor-pointer opacity-0"
              onChange={e=>save({...local,worker:e.target.value,model:'default'})}>
              <option value="">{tr('bot.auto')}</option>
              {desk.workers.map(w=><option key={w.id} value={w.id} disabled={!w.admitted}>{workerName(w.id)} {w.reason}</option>)}
            </select>
          </label>
          {worker?.id==='claude' && desk.models.length>1 && <label className="relative flex max-w-[185px] items-center gap-1 px-1.5 py-1 text-xs text-rex-text-muted focus-within:outline">
            <Sparkles size={14}/><span className="truncate">{modelName(model)}</span><ChevronDown size={12}/>
            <select aria-label={tr('bot.model')} value={model} className="absolute inset-0 w-full cursor-pointer opacity-0"
              onChange={e=>save({...local,model:e.target.value})}>
              {desk.models.map(id=><option key={id} value={id}>{modelName(id)}</option>)}
            </select>
          </label>}
          {accelerationWorkers.length>0 && <>
            <label className="relative flex items-center gap-1 px-1 py-1 text-xs text-rex-text-muted focus-within:outline">
              <Sparkles size={14}/>{tr('bot.accelerationDefault')}<ChevronDown size={12}/>
              <select aria-label={tr('bot.accelerationDefault')} value={accelerationValue}
                className="absolute inset-0 w-full cursor-pointer opacity-0" onChange={e=>setAcceleration(e.target.value)}>
                <option value="off">{tr('bot.accelerationOff')}</option>
                <option value="analysis">{tr('bot.accelerationAnalysis')}</option>
                <option value="work">{tr('bot.accelerationWork')}</option>
              </select>
            </label>
            <label className="relative flex items-center gap-1 px-1 py-1 text-xs text-rex-text-muted focus-within:outline">
              {tr('bot.accelerationTask')}<ChevronDown size={12}/>
              <select aria-label={tr('bot.accelerationTask')} value={draft.accelerationOverride || 'inherit'}
                className="absolute inset-0 w-full cursor-pointer opacity-0"
                onChange={e=>edit({accelerationOverride:e.target.value as AccelerationOverride})}>
                <option value="inherit">{tr('bot.accelerationInherit')}</option>
                <option value="analysis">{tr('bot.accelerationAnalysis')}</option>
                <option value="work">{tr('bot.accelerationWork')}</option>
                <option value="off">{tr('bot.accelerationOff')}</option>
              </select>
            </label>
          </>}
        </>}
        <button aria-label={tr('bot.send')} disabled={!canSend} type="submit" className={'ml-auto grid size-8 shrink-0 cursor-pointer place-items-center border-[1.5px] border-rex-border '+ yellow+' '+focus}>
          <ArrowUp size={18} strokeWidth={2.5}/>
        </button>
      </div>
    </form>
    <div className="flex items-center justify-center gap-3 py-[clamp(5px,calc(3dvh-13px),12px)] text-[11px] text-rex-text-muted">
      <button onClick={()=>show('about')} className="cursor-pointer hover:underline">{plugin?tr('bot.pluginScope'):tr('bot.disclaimer')}</button>
      <span className="hidden sm:block">{tr('bot.newline')}</span>
    </div>
  </div>;
}
