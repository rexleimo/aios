'use client';

import { t as tr } from '../../../../../i18n/t.mjs';
import { useEffect, useRef } from 'react';
import { ArrowRight, Check, ChevronRight, FileCode2, GitBranch, MessagesSquare, PanelRight, Pause, Play, RotateCcw, ShieldCheck, SquareTerminal, X } from 'lucide-react';
import { useBot } from './provider';
import { busy, canApply, modelName, needsDecision, pending, problem, workerName, type Turn } from './state';
import { Btn, IconBtn, Logo, StageIcon, Status, focus, muted } from './parts/ui';
import { Composer } from './composer';
import { Inspector } from './inspector';
import { RegressionProgress, RegressionScope } from './parts/regression';

function Welcome({ project }:{project:string}) {
  const { edit, show, desk, online, save, draft } = useBot();
  return <div className="my-auto py-5">
    <div className="mb-6 flex items-center gap-3"><Logo/><strong>AIOS</strong><span className="text-xs text-rex-text-muted">/ {project}</span></div>
    <h2 className="text-[clamp(24px,3vw,36px)] font-black tracking-tight">{tr('bot.welcome')}</h2>
    <p className="mt-2 mb-6 text-sm leading-6 text-rex-text-muted">{tr('bot.welcomeHint')}</p>
    <div className="divide-y divide-rex-border/20 border-y border-rex-border/20">
      {desk.workers.some(w=>w.id==='codex' && w.admitted) && !draft.text && !draft.files.length && !draft.noteId &&
        <button disabled={!online} onClick={()=>{
          save(prev=>({...prev,worker:'codex',model:'default'}));
          edit({mode:'task',text:tr('bot.regressionPrompt'),plugin:undefined});
          document.getElementById('bot-draft')?.focus();
        }} className={'flex w-full cursor-pointer items-center gap-3 px-1 py-3.5 text-left text-sm hover:bg-rex-panel '+focus}>
          <SquareTerminal size={17}/>{tr('bot.regressionShortcut')}<ArrowRight size={15} className="ml-auto shrink-0"/>
        </button>}
      {([
        [FileCode2,'attachTask','task','fixRequest'],
        [GitBranch,'askReview','chat','reviewPrompt'],
        [MessagesSquare,'sampleChat','chat','chatPrompt'],
      ] as const).map(([Icon,label,mode,prompt])=>
        <button key={label} disabled={!online} onClick={()=>{
          edit({mode,text:tr('bot.'+prompt),plugin:undefined});
          if (label!=='sampleChat') show('context');
          else document.getElementById('bot-draft')?.focus();
        }} className={'flex w-full cursor-pointer items-center gap-3 px-1 py-3.5 text-left text-sm hover:bg-rex-panel '+focus}>
          <Icon size={17}/>{tr('bot.'+label)}<ArrowRight size={15} className="ml-auto shrink-0"/>
        </button>)}
    </div>
    <div className="mt-5 flex flex-wrap items-center gap-1">
      <Btn onClick={()=>show('clock')}>{tr('bot.scheduleLink')}</Btn>
      <Btn onClick={()=>show('plugins')}>{tr('bot.pluginLink')}</Btn>
      <span className="ml-auto text-xs text-rex-text-muted">{desk.workers.filter(w=>w.admitted).map(w=>workerName(w.id)).join(' · ')}</span>
    </div>
  </div>;
}

function Decision({run:r}:{run:Turn}) {
  const {act,inspect,show,submitting,submit,desk}=useBot();
  const approvalId=needsDecision(r);
  const denied=r.check?.status==='denied'||r.status==='cancelled';
  const review=desk.workers.find(w=>w.id!==r.workerId && w.admitted);
  if(approvalId) return <section className="mt-5 border-[1.5px] border-rex-border bg-rex-bg shadow-[3px_3px_0_var(--color-rex-border)]">
    <div className="flex items-center gap-2 border-b border-rex-border/20 bg-rex-panel-strong px-4 py-2.5 text-[13px] font-bold">
      <ShieldCheck size={17}/>{tr('bot.needsApproval')}<span className="ml-auto text-[11px] font-normal text-rex-text-muted">{tr('bot.thisRun')}</span>
    </div>
    <div className="space-y-3 px-4 py-3.5">
      {r.check?.regression ? <RegressionScope check={r.check}/> :
        <p className="text-[13px]">{r.check?tr('bot.askCheck'):tr('bot.outside')}</p>}
      <button onClick={()=>inspect('log',r.id)} className="flex w-full cursor-pointer items-center gap-2 bg-rex-panel px-3 py-2 text-left font-rex-mono text-xs break-all hover:underline">
        <SquareTerminal size={15}/>{r.check?.command.join(' ')||r.approval?.path}<ChevronRight className="ml-auto" size={13}/>
      </button>
      <div className="flex flex-wrap items-center gap-2">
        {r.check && <Btn tone="primary" disabled={submitting} onClick={()=>act(r,'approve',{approvalId,decision:'approve'})}><Check size={15}/>{tr(r.check.regression?'bot.regressionAllow':'bot.allow')}</Btn>}
        <Btn disabled={submitting} onClick={()=>act(r,'approve',{approvalId,decision:'deny'})}><X size={14}/>{tr('bot.deny')}</Btn>
        <Btn className="ml-auto" onClick={()=>show('handoff')}>{tr('bot.takeover')}</Btn>
      </div>
    </div>
  </section>;
  if (r.check?.regression) return null;
  return <div className="mt-3 flex flex-wrap items-center gap-2 text-xs" role="status">
    <Status stage={r.status}/>
    {denied && <span>{tr('bot.notRun')}</span>}
    {r.appliedAt && <span className="font-semibold text-rex-green">{tr('bot.applied')}</span>}
    {r.check?.status==='passed' && <span className="text-rex-green">{tr('bot.checkPassed')}</span>}
    {r.check?.status==='failed' && <span className="text-rex-danger">{tr('bot.checkFailed')}</span>}
    {r.mode==='task' && <Btn onClick={()=>inspect('log',r.id)}>{tr('bot.seeLogs')}</Btn>}
    {['paused','cancelled','failed'].includes(r.status) && r.mode!=='plugin' &&
      <Btn tone="plain" disabled={submitting} onClick={()=>submit({text:r.text,mode:r.mode,files:r.files||[],workerId:r.workerId,model:r.model})}>
        {r.status==='paused'?<Play size={14}/>:<RotateCcw size={14}/>}{tr('bot.retry')}</Btn>}
    {busy(r.status) && r.mode!=='plugin' && r.check?.status!=='executing' && <>
      <Btn disabled={submitting} onClick={()=>act(r,'interrupt')}><Pause size={14}/>{tr('bot.interrupt')}</Btn>
      <Btn onClick={()=>show('handoff')}>{tr('bot.takeover')}</Btn>
    </>}
    {r.mode==='task' && r.status==='completed' && <>
      {r.diff && <Btn onClick={()=>inspect('diff',r.id)}>{tr('bot.seeDiff')}<ArrowRight size={13}/></Btn>}
      {r.diff && <Btn disabled={submitting} onClick={()=>submit({text:tr('bot.explain')})}>{tr('bot.explain')}</Btn>}
      {r.diff && review && <Btn disabled={submitting} onClick={()=>submit({text:tr('bot.reviewPrompt'),workerId:review.id})}>
        {tr('bot.reviewWith',{worker:workerName(review.id)})}</Btn>}
    </>}
  </div>;
}

function TurnView({turn:r,latest}:{turn:Turn;latest:boolean}) {
  const { inspect,run,show }=useBot();
  const otherTask=pending(run)&&!latest;
  return <article className="space-y-5">
    <div className="ml-auto w-fit max-w-[94%] border-l-[3px] border-rex-border bg-rex-panel px-4 py-3 text-[14px] leading-6 break-words whitespace-pre-wrap">
      {!!r.files?.length && <div className={muted}>{r.files.join(' · ')}</div>}{r.text}
    </div>
    <div className="flex gap-3">
      <div className="hidden sm:block"><Logo/></div>
      <div className="min-w-0 flex-1">
        <div className="mb-2 flex flex-wrap items-center gap-2">
          <strong>AIOS</strong><span className={muted}>{workerName(r.workerId)} {r.mode!=='plugin' && ' · '+modelName(r.model)}</span>
          <time className="ml-auto text-[11px] text-rex-text-muted" title={r.createdAt}>{new Date(r.createdAt).toLocaleTimeString([], {hour:'2-digit',minute:'2-digit'})}</time>
        </div>
        {r.summary && (!r.check?.regression || r.check.status==='pending') && <p className="text-[14px] leading-[1.85] break-words whitespace-pre-wrap">{r.summary}</p>}
        {r.check?.regression && <RegressionProgress turn={r}/>}
        {r.error && !['approval-denied','command-failed'].includes(r.error) && <p className="text-sm break-words text-rex-danger">{problem(r.error)}</p>}
        {r.mode==='task' && !r.check?.regression && <button onClick={()=>inspect(r.diff?'diff':'track',r.id)}
          className={'mt-3 flex w-full cursor-pointer items-center gap-2.5 border-y border-rex-border/20 py-2.5 text-left text-[13px] hover:bg-rex-panel '+focus}>
          <Logo worker={r.workerId}/><strong>{workerName(r.workerId)}</strong>
          <span className="min-w-0 flex-1 truncate text-rex-text-muted">{r.changed?.length?tr('bot.filesChanged',{count:r.changed.length}):r.events?.at(-1)?.message||tr('bot.details')}</span>
          <StageIcon stage={r.status}/><ChevronRight size={14}/>
        </button>}
        {(latest||needsDecision(r)) && <Decision run={r}/>}
        {canApply(r) && !otherTask && <Btn className="mt-3" tone="primary" onClick={()=>{inspect('diff',r.id);show('apply');}}>{tr('bot.reviewApply')}</Btn>}
        {r.appliedAt && !latest && <span className={muted}>{tr('bot.applied')}</span>}
      </div>
    </div>
  </article>;
}

export function Conversation({project}:{project:string}) {
  const {current,run,inspector,expand,show,note,temporary}=useBot();
  const end=useRef<HTMLDivElement>(null);
  useEffect(()=>{
    const node=end.current;
    if (!node) return;
    const reveal=()=>{node.scrollTop=node.scrollHeight;};
    reveal();
    const observer=new ResizeObserver(reveal);
    observer.observe(node);
    return ()=>observer.disconnect();
  },[current.id,run?.id,run?.status]);
  return <div className="relative flex min-h-0 flex-1 bg-rex-bg">
    <section aria-label={tr('bot.region')} className="relative flex min-w-0 flex-1 flex-col">
      <div className="flex h-12 shrink-0 items-center gap-2 border-b border-rex-border/15 px-3 sm:px-5">
        <button className="flex min-w-0 cursor-pointer items-center gap-2 text-[13px] font-semibold hover:underline" onClick={()=>show('sessions')}>
          <MessagesSquare size={16}/>{tr('bot.sessions')}</button>
        {run&&<><span className="text-rex-text-muted">/</span><Status stage={run.status}/></>}
        <span className="ml-auto"/>
        <Btn onClick={()=>show('memory')}>{tr('bot.memory')}</Btn>
        <IconBtn label={inspector?tr('bot.collapse'):tr('bot.details')} onClick={()=>expand(!inspector)}><PanelRight size={17}/></IconBtn>
      </div>
      <div ref={end} className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
        <div className="mx-auto flex min-h-full w-full max-w-[810px] flex-col gap-8 px-4 py-5 sm:px-7 lg:px-9 lg:py-7">
          {current.turns.length?current.turns.map(r=><TurnView key={r.id} turn={r} latest={r.id===run?.id}/>):<Welcome project={project}/>}
        </div>
      </div>
      <Composer/>
      {note && <div className="absolute bottom-36 left-1/2 z-10 max-w-full -translate-x-1/2 bg-rex-text px-3 py-2 text-xs text-rex-bg" role="status">{note}</div>}
      {temporary && <p className="text-center text-xs text-rex-orange">{tr('bot.temporary')}</p>}
    </section>
    {inspector && !!run && <Inspector project={project}/>}
  </div>;
}
